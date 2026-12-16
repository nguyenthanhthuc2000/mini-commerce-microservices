// Package messaging holds the event contracts. See docs/event-contracts.md.
package messaging

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Routing keys of the events published by this service.
const EventOrderCreated = "order.created"

const producer = "order-service"

// Envelope wraps every event.
type Envelope struct {
	EventID       uuid.UUID       `json:"event_id"`
	EventType     string          `json:"event_type"`
	Version       int             `json:"version"`
	OccurredAt    time.Time       `json:"occurred_at"`
	Producer      string          `json:"producer"`
	CorrelationID string          `json:"correlation_id"`
	Data          json.RawMessage `json:"data"`
}

// OrderCreated is the data of order.created v1.
type OrderCreated struct {
	OrderID uuid.UUID   `json:"order_id"`
	UserID  int64       `json:"user_id"`
	Items   []OrderItem `json:"items"`
}

// OrderItem is one product in an order event.
type OrderItem struct {
	ProductID int64 `json:"product_id"`
	Quantity  int   `json:"quantity"`
}

// NewEnvelope builds a version 1 event.
func NewEnvelope(eventType, correlationID string, data any) (Envelope, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return Envelope{}, fmt.Errorf("generate event id: %w", err)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return Envelope{}, fmt.Errorf("marshal %s: %w", eventType, err)
	}
	return Envelope{
		EventID: id, EventType: eventType, Version: 1, OccurredAt: time.Now().UTC(),
		Producer: producer, CorrelationID: correlationID, Data: raw,
	}, nil
}
