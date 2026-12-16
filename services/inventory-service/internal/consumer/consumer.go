// Package consumer turns events into service calls.
package consumer

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/model"
)

// StockService is what the consumer needs from the business layer.
type StockService interface {
	OrderCreated(ctx context.Context, event *messaging.Envelope, orderID uuid.UUID, items []model.Item) error
	OrderCancelled(ctx context.Context, event *messaging.Envelope, orderID uuid.UUID) error
}

var errInvalidData = errors.New("invalid event data")

// New returns the handler for the events from Order.
func New(stocks StockService) messaging.Handler {
	return func(ctx context.Context, event *messaging.Envelope) error {
		switch event.EventType {
		case messaging.EventOrderCreated:
			data, err := messaging.ParseData[messaging.OrderCreated](event)
			if err != nil {
				return err
			}
			items, err := validItems(&data)
			if err != nil {
				return err
			}
			return stocks.OrderCreated(ctx, event, data.OrderID, items)
		case messaging.EventOrderCancelled:
			data, err := messaging.ParseData[messaging.OrderCancelled](event)
			if err != nil {
				return err
			}
			if data.OrderID == uuid.Nil {
				return messaging.Permanent(errInvalidData)
			}
			return stocks.OrderCancelled(ctx, event, data.OrderID)
		default:
			return messaging.Permanent(fmt.Errorf("unknown event type %q", event.EventType))
		}
	}
}

// validItems rejects orders the database would refuse on every retry. A negative quantity would
// even add stock.
func validItems(data *messaging.OrderCreated) ([]model.Item, error) {
	if data.OrderID == uuid.Nil || len(data.Items) == 0 {
		return nil, messaging.Permanent(errInvalidData)
	}
	items := make([]model.Item, 0, len(data.Items))
	seen := make(map[int64]bool, len(data.Items))
	for _, item := range data.Items {
		if item.ProductID <= 0 || item.Quantity <= 0 || item.Quantity > math.MaxInt32 || seen[item.ProductID] {
			return nil, messaging.Permanent(errInvalidData)
		}
		seen[item.ProductID] = true
		items = append(items, model.Item{ProductID: item.ProductID, Quantity: item.Quantity})
	}
	return items, nil
}
