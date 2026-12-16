// Package service holds the business logic and owns the transactions.
package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/logger"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/model"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/repository"
)

// DB is the connection pool.
type DB interface {
	repository.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Repository is the storage the service needs.
type Repository interface {
	Levels(ctx context.Context, db repository.DBTX, productIDs []int64) (map[int64]int, error)
	EnsureStock(ctx context.Context, db repository.DBTX, productID int64) error
	AddAvailable(ctx context.Context, db repository.DBTX, productID int64, delta int) (model.StockLevel, error)
	InsertAdjustment(ctx context.Context, db repository.DBTX, a model.Adjustment) error
	TakeStock(ctx context.Context, db repository.DBTX, item model.Item) (bool, error)
	StockExists(ctx context.Context, db repository.DBTX, productID int64) (bool, error)
	InsertReservation(ctx context.Context, db repository.DBTX, orderID uuid.UUID, item model.Item) error
	LockReservedStock(ctx context.Context, db repository.DBTX, orderID uuid.UUID) error
	ReleaseStock(ctx context.Context, db repository.DBTX, orderID uuid.UUID) (int, error)
	MarkProcessed(ctx context.Context, db repository.DBTX, event *messaging.Envelope) (bool, error)
	LockOrder(ctx context.Context, db repository.DBTX, orderID uuid.UUID) error
	InsertTombstone(ctx context.Context, db repository.DBTX, orderID uuid.UUID) error
	IsCancelled(ctx context.Context, db repository.DBTX, orderID uuid.UUID) (bool, error)
	InsertOutbox(ctx context.Context, db repository.DBTX, orderID uuid.UUID, event *messaging.Envelope) error
}

// Stocks implements the stock use cases.
type Stocks struct {
	db   DB
	repo Repository
}

// NewStocks wires the service.
func NewStocks(db DB, repo Repository) *Stocks { return &Stocks{db: db, repo: repo} }

// Levels returns the available quantity per product; products without a stock row are absent.
func (s *Stocks) Levels(ctx context.Context, productIDs []int64) (map[int64]int, error) {
	return s.repo.Levels(ctx, s.db, productIDs)
}

// Adjust changes the available stock and records who did it and why.
func (s *Stocks) Adjust(ctx context.Context, a model.Adjustment) (model.StockLevel, error) {
	var level model.StockLevel
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := s.repo.EnsureStock(ctx, tx, a.ProductID); err != nil {
			return err
		}
		var err error
		if level, err = s.repo.AddAvailable(ctx, tx, a.ProductID, a.Delta); err != nil {
			return err
		}
		return s.repo.InsertAdjustment(ctx, tx, a)
	})
	if err != nil {
		return model.StockLevel{}, err
	}
	logger.From(ctx).InfoContext(ctx, "stock adjusted",
		"product_id", a.ProductID, "delta", a.Delta, "created_by", a.CreatedBy, "available", level.Available)
	return level, nil
}

// Reserve takes stock for every item or for none. A non-nil failure is a normal outcome: the
// transaction stays usable, so the caller can write the reply event in it.
func (s *Stocks) Reserve(ctx context.Context, tx pgx.Tx, orderID uuid.UUID, items []model.Item) (*model.ReservationFailure, error) {
	// Every transaction locks products in the same order, so two orders cannot deadlock
	sorted := slices.Clone(items)
	slices.SortFunc(sorted, func(a, b model.Item) int { return cmp.Compare(a.ProductID, b.ProductID) })

	savepoint, err := tx.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("create savepoint: %w", err)
	}
	defer func() { _ = savepoint.Rollback(ctx) }() // no effect after a commit

	for _, item := range sorted {
		taken, err := s.repo.TakeStock(ctx, savepoint, item)
		if err != nil {
			return nil, err
		}
		if !taken {
			return s.failure(ctx, savepoint, item.ProductID)
		}
		if err := s.repo.InsertReservation(ctx, savepoint, orderID, item); err != nil {
			return nil, err
		}
	}
	if err := savepoint.Commit(ctx); err != nil {
		return nil, fmt.Errorf("release savepoint: %w", err)
	}
	return nil, nil //nolint:nilnil // no failure and no error: everything is reserved
}

func (s *Stocks) failure(ctx context.Context, savepoint pgx.Tx, productID int64) (*model.ReservationFailure, error) {
	exists, err := s.repo.StockExists(ctx, savepoint, productID)
	if err != nil {
		return nil, err
	}
	if err := savepoint.Rollback(ctx); err != nil {
		return nil, fmt.Errorf("roll back to savepoint: %w", err)
	}
	reason := model.ReasonInsufficientStock
	if !exists {
		reason = model.ReasonProductNotFound
	}
	return &model.ReservationFailure{ProductID: productID, Reason: reason}, nil
}

// Release returns the stock an order still holds. An order without reservations is not an error.
func (s *Stocks) Release(ctx context.Context, tx pgx.Tx, orderID uuid.UUID) error {
	if err := s.repo.LockReservedStock(ctx, tx, orderID); err != nil {
		return err
	}
	_, err := s.repo.ReleaseStock(ctx, tx, orderID)
	return err
}

func (s *Stocks) withTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no effect after a commit
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}
