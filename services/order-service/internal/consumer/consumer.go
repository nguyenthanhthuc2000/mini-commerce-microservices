// Package consumer turns events into service calls.
package consumer

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/model"
)

// OrderService is what the consumer needs from the business layer.
type OrderService interface {
	Confirm(ctx context.Context, event *messaging.Envelope, id uuid.UUID) error
	Reject(ctx context.Context, event *messaging.Envelope, id uuid.UUID, reason model.RejectReason) error
}

var errInvalidData = errors.New("invalid event data")

// New returns the handler for the events from Inventory.
func New(orders OrderService) messaging.Handler {
	return func(ctx context.Context, event *messaging.Envelope) error {
		switch event.EventType {
		case messaging.EventInventoryReserved:
			data, err := messaging.ParseData[messaging.InventoryReserved](event)
			if err != nil {
				return err
			}
			if data.OrderID == uuid.Nil {
				return messaging.Permanent(errInvalidData)
			}
			return orders.Confirm(ctx, event, data.OrderID)
		case messaging.EventReservationFailed:
			data, err := messaging.ParseData[messaging.ReservationFailed](event)
			if err != nil {
				return err
			}
			reason := model.RejectReason(data.Reason)
			if data.OrderID == uuid.Nil || (reason != model.RejectInsufficientStock && reason != model.RejectProductNotFound) {
				return messaging.Permanent(errInvalidData)
			}
			return orders.Reject(ctx, event, data.OrderID, reason)
		default:
			return messaging.Permanent(fmt.Errorf("unknown event type %q", event.EventType))
		}
	}
}
