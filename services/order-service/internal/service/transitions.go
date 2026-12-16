package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/logger"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/model"
)

// Cancel cancels the user's order and tells Inventory to release its stock. Cancelling twice is
// not an error.
func (s *Orders) Cancel(ctx context.Context, userID int64, id uuid.UUID) (*model.Order, error) {
	var order *model.Order
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		cancelled, err := s.repo.Cancel(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if order, err = s.repo.FindForUser(ctx, tx, userID, id); err != nil {
			return err
		}
		if !cancelled {
			if order.Status == model.StatusCancelled {
				return nil
			}
			return model.ErrNotCancellable
		}
		event, err := messaging.NewEnvelope(messaging.EventOrderCancelled, logger.CorrelationID(ctx),
			messaging.OrderCancelled{OrderID: id, Reason: messaging.CancelReasonUser})
		if err != nil {
			return err
		}
		return s.repo.InsertOutbox(ctx, tx, id, &event)
	})
	if err != nil {
		return nil, err
	}
	logger.From(ctx).InfoContext(ctx, "order cancelled", "order_id", id)
	return order, nil
}

// Confirm handles inventory.reserved.
func (s *Orders) Confirm(ctx context.Context, event *messaging.Envelope, id uuid.UUID) error {
	return s.transition(ctx, event, id, func(tx pgx.Tx) (bool, error) { return s.repo.Confirm(ctx, tx, id) })
}

// Reject handles inventory.reservation_failed.
func (s *Orders) Reject(ctx context.Context, event *messaging.Envelope, id uuid.UUID, reason model.RejectReason) error {
	return s.transition(ctx, event, id, func(tx pgx.Tx) (bool, error) { return s.repo.Reject(ctx, tx, id, reason) })
}

// transition applies an event once. An event for an order that is no longer PENDING is stale,
// for example because the user cancelled meanwhile; ignoring it is the correct result.
func (s *Orders) transition(ctx context.Context, event *messaging.Envelope, id uuid.UUID, change func(pgx.Tx) (bool, error)) error {
	outcome := "already handled"
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		isNew, err := s.repo.MarkProcessed(ctx, tx, event)
		if err != nil || !isNew {
			return err
		}
		changed, err := change(tx)
		if err != nil {
			return err
		}
		outcome = "stale"
		if changed {
			outcome = "applied"
		}
		return nil
	})
	if err != nil {
		return err
	}
	logger.From(ctx).InfoContext(ctx, "event handled", "event_type", event.EventType, "order_id", id, "outcome", outcome)
	return nil
}
