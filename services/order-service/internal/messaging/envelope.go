// Package messaging holds the event contracts and the RabbitMQ plumbing. See docs/event-contracts.md.
//
// Every file except events.go is the same in Order and Inventory: change both together.
package messaging

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	supportedVersion       = 1
	maxCorrelationIDLength = 64 // VARCHAR(64) in outbox_events
)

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
		EventID: id, EventType: eventType, Version: supportedVersion, OccurredAt: time.Now().UTC(),
		Producer: producer, CorrelationID: correlationID, Data: raw,
	}, nil
}

// ParseEnvelope reads a message body. Every error is permanent: the body will not get better.
func ParseEnvelope(body []byte) (*Envelope, error) {
	var e Envelope
	if err := json.Unmarshal(body, &e); err != nil {
		return nil, Permanent(fmt.Errorf("parse envelope: %w", err))
	}
	switch {
	case e.EventID == uuid.Nil:
		return nil, Permanent(errors.New("event_id is missing"))
	case e.Version != supportedVersion:
		return nil, Permanent(fmt.Errorf("unsupported version %d", e.Version))
	case len(e.CorrelationID) > maxCorrelationIDLength:
		return nil, Permanent(errors.New("correlation_id is too long"))
	}
	return &e, nil
}

// ParseData reads the data of an event. Unknown fields are ignored, so publishers can add some.
func ParseData[T any](e *Envelope) (T, error) {
	var data T
	if err := json.Unmarshal(e.Data, &data); err != nil {
		return data, Permanent(fmt.Errorf("parse data of %s: %w", e.EventType, err))
	}
	return data, nil
}
