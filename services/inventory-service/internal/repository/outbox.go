package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/messaging"
)

// InsertOutbox queues an event for the relay. Call it in the transaction of the business change.
func (*Repository) InsertOutbox(ctx context.Context, db DBTX, orderID uuid.UUID, event *messaging.Envelope) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}
	_, err = db.Exec(ctx, `
INSERT INTO outbox_events (id, aggregate_id, routing_key, payload, correlation_id)
VALUES ($1, $2, $3, $4, $5)`, event.EventID, orderID, event.EventType, payload, event.CorrelationID)
	if err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

// MarkProcessed records a consumed event. It returns false if the event was already handled.
func (*Repository) MarkProcessed(ctx context.Context, db DBTX, event *messaging.Envelope) (bool, error) {
	tag, err := db.Exec(ctx, `
INSERT INTO processed_events (event_id, event_type) VALUES ($1, $2) ON CONFLICT (event_id) DO NOTHING`,
		event.EventID, event.EventType)
	if err != nil {
		return false, fmt.Errorf("mark event processed: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// OutboxEvent is an event waiting to be published.
type OutboxEvent struct {
	ID            uuid.UUID
	RoutingKey    string
	Payload       []byte
	CorrelationID string
}

// LockUnpublished locks the oldest events that are due, skipping those another relay works on.
func (*Repository) LockUnpublished(ctx context.Context, db DBTX, limit int) ([]OutboxEvent, error) {
	rows, err := db.Query(ctx, `
SELECT id, routing_key, payload, COALESCE(correlation_id, '') AS correlation_id
FROM outbox_events
WHERE published_at IS NULL AND next_attempt_at <= now()
ORDER BY created_at
LIMIT $1
FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, fmt.Errorf("query outbox: %w", err)
	}
	events, err := pgx.CollectRows(rows, pgx.RowToStructByName[OutboxEvent])
	if err != nil {
		return nil, fmt.Errorf("read outbox: %w", err)
	}
	return events, nil
}

// MarkPublished records that the broker has the events.
func (*Repository) MarkPublished(ctx context.Context, db DBTX, ids []uuid.UUID) error {
	if _, err := db.Exec(ctx, `UPDATE outbox_events SET published_at = now() WHERE id = ANY($1)`, ids); err != nil {
		return fmt.Errorf("mark events published: %w", err)
	}
	return nil
}

// MarkFailed postpones an event by 5s, doubling up to 60s, so it cannot block newer ones.
func (*Repository) MarkFailed(ctx context.Context, db DBTX, id uuid.UUID, cause string) error {
	// clock_timestamp, because now() is the start of the transaction, before the wait for confirms
	_, err := db.Exec(ctx, `
UPDATE outbox_events
SET attempts        = attempts + 1,
    last_error      = $2,
    next_attempt_at = clock_timestamp() + LEAST(5 * 2 ^ LEAST(attempts, 10), 60) * interval '1 second'
WHERE id = $1`, id, cause)
	if err != nil {
		return fmt.Errorf("mark event failed: %w", err)
	}
	return nil
}

// DeleteOldEvents deletes one batch of published outbox rows and one of processed events, both
// older than 7 days, and returns the size of the larger. Unpublished events are never deleted.
func (*Repository) DeleteOldEvents(ctx context.Context, db DBTX, limit int) (int, error) {
	published, err := db.Exec(ctx, `
DELETE FROM outbox_events WHERE id IN (
    SELECT id FROM outbox_events WHERE published_at < now() - interval '7 days' LIMIT $1)`, limit)
	if err != nil {
		return 0, fmt.Errorf("delete published events: %w", err)
	}
	processed, err := db.Exec(ctx, `
DELETE FROM processed_events WHERE event_id IN (
    SELECT event_id FROM processed_events WHERE processed_at < now() - interval '7 days' LIMIT $1)`, limit)
	if err != nil {
		return 0, fmt.Errorf("delete processed events: %w", err)
	}
	return int(max(published.RowsAffected(), processed.RowsAffected())), nil
}
