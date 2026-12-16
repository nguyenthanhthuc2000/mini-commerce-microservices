package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/logger"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/model"
)

// OrderCreated reserves the stock of an order and writes the reply event, following
// docs/architecture.md §6.1.
func (s *Stocks) OrderCreated(ctx context.Context, event *messaging.Envelope, orderID uuid.UUID, items []model.Item) error {
	return s.handleOnce(ctx, event, orderID, func(tx pgx.Tx) (string, error) {
		cancelled, err := s.repo.IsCancelled(ctx, tx, orderID)
		if err != nil {
			return "", err
		}
		if cancelled {
			return "order already cancelled", nil // Order does not wait for a reply
		}
		failure, err := s.Reserve(ctx, tx, orderID, items)
		if err != nil {
			return "", err
		}
		if failure != nil {
			return string(failure.Reason), s.reply(ctx, tx, orderID, messaging.EventReservationFailed, messaging.ReservationFailed{
				OrderID: orderID, Reason: string(failure.Reason), ProductID: failure.ProductID,
			})
		}
		data := messaging.InventoryReserved{OrderID: orderID}
		for _, item := range items {
			data.Items = append(data.Items, messaging.OrderItem{ProductID: item.ProductID, Quantity: item.Quantity})
		}
		return "reserved", s.reply(ctx, tx, orderID, messaging.EventInventoryReserved, data)
	})
}

// OrderCancelled releases the stock of an order, and prevents a late order.created from reserving it.
func (s *Stocks) OrderCancelled(ctx context.Context, event *messaging.Envelope, orderID uuid.UUID) error {
	return s.handleOnce(ctx, event, orderID, func(tx pgx.Tx) (string, error) {
		if err := s.repo.InsertTombstone(ctx, tx, orderID); err != nil {
			return "", err
		}
		return "released", s.Release(ctx, tx, orderID)
	})
}

// handleOnce skips events that were already handled and locks the order before anything is read.
func (s *Stocks) handleOnce(ctx context.Context, event *messaging.Envelope, orderID uuid.UUID, fn func(pgx.Tx) (string, error)) error {
	outcome := "already handled"
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		isNew, err := s.repo.MarkProcessed(ctx, tx, event)
		if err != nil || !isNew {
			return err
		}
		if err := s.repo.LockOrder(ctx, tx, orderID); err != nil {
			return err
		}
		outcome, err = fn(tx)
		return err
	})
	if err != nil {
		return err
	}
	logger.From(ctx).InfoContext(ctx, "event handled", "event_type", event.EventType, "order_id", orderID, "outcome", outcome)
	return nil
}

func (s *Stocks) reply(ctx context.Context, tx pgx.Tx, orderID uuid.UUID, eventType string, data any) error {
	event, err := messaging.NewEnvelope(eventType, logger.CorrelationID(ctx), data)
	if err != nil {
		return err
	}
	return s.repo.InsertOutbox(ctx, tx, orderID, &event)
}
