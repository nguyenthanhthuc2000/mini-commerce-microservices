package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/logger"
)

const (
	retrySuffix = ".retry"
	deadSuffix  = ".dlq"

	prefetch       = 10 // also the number of messages handled in parallel
	maxRetries     = 3
	handleTimeout  = 10 * time.Second
	pingTimeout    = 2 * time.Second
	publishTimeout = 5 * time.Second
	maxResubscribe = 5 * time.Second
	maxPause       = 30 * time.Second
	maxErrorLength = 500
)

// Handler handles one event. It commits before it returns nil.
type Handler func(ctx context.Context, event *Envelope) error

// Consumer reads Queue and decides what happens to each message. See docs/event-contracts.md §4.
type Consumer struct {
	conn       *Connection
	handle     Handler
	ping       func(context.Context) error
	subscribed atomic.Bool
}

// NewConsumer returns a consumer. ping checks the database the handler needs.
func NewConsumer(conn *Connection, handle Handler, ping func(context.Context) error) *Consumer {
	return &Consumer{conn: conn, handle: handle, ping: ping}
}

// Ready reports whether the consumer is subscribed; it is not while paused.
func (c *Consumer) Ready() bool { return c.subscribed.Load() }

// Run consumes until ctx is done, then finishes the messages in progress.
func (c *Consumer) Run(ctx context.Context) {
	backoff := Backoff{Max: maxResubscribe}
	for ctx.Err() == nil {
		start := time.Now()
		err := c.consume(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > stableAfter {
			backoff.Reset()
		}
		var unavailable *UnavailableError
		if errors.As(err, &unavailable) {
			c.pause(ctx, err)
			continue
		}
		if !errors.Is(err, ErrNotConnected) { // the connection logs that itself
			slog.WarnContext(ctx, "consumer stopped, subscribing again", "queue", Queue, "error", err)
		}
		Sleep(ctx, backoff.Next())
	}
}

// pause waits for the database. RabbitMQ keeps the messages meanwhile, and none uses up its retries.
func (c *Consumer) pause(ctx context.Context, cause error) {
	slog.WarnContext(ctx, "consumer paused", "queue", Queue, "error", cause)
	backoff := Backoff{Max: maxPause}
	for Sleep(ctx, backoff.Next()) {
		if c.databaseAnswers(ctx) {
			slog.InfoContext(ctx, "consumer resumed", "queue", Queue)
			return
		}
	}
}

func (c *Consumer) databaseAnswers(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	return c.ping(ctx) == nil
}

// consume subscribes and handles messages until something requires a new channel.
func (c *Consumer) consume(ctx context.Context) error {
	ch, err := c.conn.Channel()
	if err != nil {
		return err
	}
	// Closing the channel returns every unacknowledged message to the queue
	defer func() { _ = ch.Close() }()
	if err := ch.Qos(prefetch, 0, false); err != nil {
		return fmt.Errorf("set prefetch: %w", err)
	}
	publisher, err := NewPublisher(ch, 1)
	if err != nil {
		return err
	}
	deliveries, err := ch.Consume(Queue, producer, false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	c.subscribed.Store(true)
	defer c.subscribed.Store(false)
	slog.InfoContext(ctx, "subscribed", "queue", Queue)

	// Messages in progress finish during a shutdown, so they do not inherit its cancellation
	dead := &deadLetters{publisher: publisher}
	work := context.WithoutCancel(ctx)
	failed := make(chan error, prefetch)
	var inFlight sync.WaitGroup
	defer inFlight.Wait() // runs before the channel is closed

	for {
		select {
		case <-ctx.Done():
			return c.unsubscribe(ch, deliveries, nil)
		case err := <-failed:
			return c.unsubscribe(ch, deliveries, err)
		case d, open := <-deliveries:
			if !open {
				return errors.New("subscription closed")
			}
			inFlight.Go(func() {
				if err := c.process(work, dead, &d); err != nil {
					failed <- err
				}
			})
		}
	}
}

// unsubscribe stops new deliveries while the channel stays open for acknowledgements.
func (*Consumer) unsubscribe(ch *amqp.Channel, deliveries <-chan amqp.Delivery, cause error) error {
	err := ch.Cancel(producer, false)
	go func() {
		for range deliveries {
			// Already sent by the broker: they return to the queue when the channel closes
		}
	}()
	if cause != nil {
		return cause
	}
	return err
}

// process settles one message. An error means it could not be settled: the channel must be closed.
func (c *Consumer) process(ctx context.Context, dead *deadLetters, d *amqp.Delivery) error {
	event, err := ParseEnvelope(d.Body)
	if err == nil {
		ctx = logger.WithCorrelationID(ctx, event.CorrelationID)
		err = c.handleSafely(ctx, event)
	}
	if err == nil {
		return settled(d.Ack(false))
	}

	var permanent *PermanentError
	if errors.As(err, &permanent) {
		return dead.add(ctx, d, err)
	}
	// The ping also catches a database that hangs, where the handler only sees a timeout
	if databaseDown(err) || !c.databaseAnswers(ctx) {
		return Unavailable(err)
	}
	retries := retryCount(d.Headers)
	if retries >= maxRetries {
		return dead.add(ctx, d, err)
	}
	logger.From(ctx).WarnContext(ctx, "event failed, will retry",
		"event_type", d.Type, "order_id", orderID(d.Body), "retries", retries, "error", err)
	return settled(d.Nack(false, false)) // never requeue: it would come back immediately, forever
}

func (c *Consumer) handleSafely(ctx context.Context, event *Envelope) (err error) {
	ctx, cancel := context.WithTimeout(ctx, handleTimeout)
	defer cancel()
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("panic: %v", cause)
		}
	}()
	return c.handle(ctx, event)
}

func settled(err error) error {
	if err != nil {
		return fmt.Errorf("settle message: %w", err)
	}
	return nil
}

// deadLetters moves messages to the DLQ.
type deadLetters struct {
	mu        sync.Mutex
	publisher *Publisher
}

func (q *deadLetters) add(ctx context.Context, d *amqp.Delivery, cause error) error {
	logger.From(ctx).ErrorContext(ctx, "event moved to the DLQ",
		"event_type", d.Type, "order_id", orderID(d.Body), "message_id", d.MessageId, "error", cause)

	// Without its death history, a message moved back by an operator gets all its retries again
	headers := maps.Clone(d.Headers)
	maps.DeleteFunc(headers, func(name string, _ any) bool {
		return name == "x-death" || strings.HasPrefix(name, "x-first-death-") || strings.HasPrefix(name, "x-last-death-")
	})
	if headers == nil {
		headers = amqp.Table{}
	}
	text := strings.ToValidUTF8(cause.Error(), "")
	headers["x-error"] = text[:min(len(text), maxErrorLength)]

	ctx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()
	q.mu.Lock()
	defer q.mu.Unlock()
	result := q.publisher.Publish(ctx, []Message{{RoutingKey: Queue + deadSuffix, Publishing: amqp.Publishing{
		Headers: headers, ContentType: d.ContentType, DeliveryMode: amqp.Persistent,
		MessageId: d.MessageId, Type: d.Type, Timestamp: d.Timestamp, Body: d.Body,
	}}})
	if result[0] != nil {
		return fmt.Errorf("publish to the DLQ: %w", result[0])
	}
	return settled(d.Ack(false))
}

// retryCount reads how often this queue has already sent the message to its retry queue.
func retryCount(headers amqp.Table) int64 {
	deaths, _ := headers["x-death"].([]any)
	for _, entry := range deaths {
		death, ok := entry.(amqp.Table)
		if ok && death["queue"] == Queue && death["reason"] == "rejected" {
			count, _ := death["count"].(int64)
			return count
		}
	}
	return 0
}

// orderID reads the order for the log, as far as the body can be read at all.
func orderID(body []byte) string {
	var message struct {
		Data struct {
			OrderID string `json:"order_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &message)
	return message.Data.OrderID
}
