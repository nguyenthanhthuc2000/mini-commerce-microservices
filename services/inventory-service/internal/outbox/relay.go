// Package outbox publishes the events that business transactions wrote to outbox_events.
//
// This package is the same in Order and Inventory: change both together.
package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/repository"
)

const (
	batchSize      = 50
	interval       = 500 * time.Millisecond
	confirmTimeout = 5 * time.Second
	roundTimeout   = 10 * time.Second
	maxDelay       = 5 * time.Second
)

// DB begins transactions.
type DB interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Repository is the storage the relay needs.
type Repository interface {
	LockUnpublished(ctx context.Context, db repository.DBTX, limit int) ([]repository.OutboxEvent, error)
	MarkPublished(ctx context.Context, db repository.DBTX, ids []uuid.UUID) error
	MarkFailed(ctx context.Context, db repository.DBTX, id uuid.UUID, cause string) error
}

// Relay moves events from the outbox to RabbitMQ. Several replicas can run at once.
type Relay struct {
	db        DB
	repo      Repository
	conn      *messaging.Connection
	publisher *messaging.Publisher
}

// NewRelay wires the relay.
func NewRelay(db DB, repo Repository, conn *messaging.Connection) *Relay {
	return &Relay{db: db, repo: repo, conn: conn}
}

// Run publishes until ctx is done, finishing the round in progress.
func (r *Relay) Run(ctx context.Context) {
	defer r.closePublisher()
	backoff := messaging.Backoff{Max: maxDelay}
	for ctx.Err() == nil {
		// A shutdown does not interrupt a round: its events would be published twice
		n, err := r.round(context.WithoutCancel(ctx))
		delay := interval
		switch {
		case errors.Is(err, messaging.ErrNotConnected): // the connection logs that itself
		case err != nil:
			slog.ErrorContext(ctx, "outbox round failed", "error", err)
			delay = backoff.Next()
		default:
			backoff.Reset()
			if n == batchSize {
				delay = 0 // there is probably more
			}
		}
		messaging.Sleep(ctx, delay)
	}
}

// round publishes one batch and returns its size.
func (r *Relay) round(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, roundTimeout)
	defer cancel()
	if err := r.openPublisher(); err != nil {
		return 0, err
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no effect after a commit

	events, err := r.repo.LockUnpublished(ctx, tx, batchSize)
	if err != nil || len(events) == 0 {
		return 0, err
	}
	results := r.publish(ctx, events)
	connectionLost := r.publisher.Closed()
	if slices.ContainsFunc(results, func(err error) bool { return errors.Is(err, context.DeadlineExceeded) }) {
		r.closePublisher() // late confirms must not reach the next round
	}

	published := make([]uuid.UUID, 0, len(events))
	for i := range events {
		switch {
		case results[i] == nil:
			published = append(published, events[i].ID)
		case connectionLost: // not the event's fault: it goes out as soon as the broker is back
		default:
			slog.ErrorContext(ctx, "event not published", "event_id", events[i].ID,
				"event_type", events[i].RoutingKey, "correlation_id", events[i].CorrelationID, "error", results[i])
			if err := r.repo.MarkFailed(ctx, tx, events[i].ID, results[i].Error()); err != nil {
				return 0, err
			}
		}
	}
	if err := r.repo.MarkPublished(ctx, tx, published); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit transaction: %w", err)
	}
	if connectionLost {
		return 0, errors.New("channel closed while publishing")
	}
	return len(events), nil
}

func (r *Relay) publish(ctx context.Context, events []repository.OutboxEvent) []error {
	messages := make([]messaging.Message, len(events))
	for i := range events {
		e := &events[i]
		messages[i] = messaging.Message{Exchange: messaging.Exchange, RoutingKey: e.RoutingKey, Publishing: amqp.Publishing{
			MessageId: e.ID.String(), Type: e.RoutingKey, ContentType: "application/json", DeliveryMode: amqp.Persistent,
			Headers: amqp.Table{"correlation_id": e.CorrelationID}, Body: e.Payload,
		}}
	}
	ctx, cancel := context.WithTimeout(ctx, confirmTimeout)
	defer cancel()
	return r.publisher.Publish(ctx, messages)
}

func (r *Relay) openPublisher() error {
	if r.publisher != nil && !r.publisher.Closed() {
		return nil
	}
	ch, err := r.conn.Channel()
	if err != nil {
		return err
	}
	r.publisher, err = messaging.NewPublisher(ch, batchSize)
	return err
}

func (r *Relay) closePublisher() {
	if r.publisher != nil {
		r.publisher.Close()
	}
}
