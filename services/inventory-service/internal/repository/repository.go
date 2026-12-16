// Package repository contains the SQL of the Inventory Service. It never begins or commits transactions.
package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/model"
)

// DBTX is satisfied by both a pool and a transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Repository reads and writes stock.
type Repository struct{}

// New returns a Repository.
func New() *Repository { return &Repository{} }

// Levels returns the available quantity of the products that have a stock row.
func (*Repository) Levels(ctx context.Context, db DBTX, productIDs []int64) (map[int64]int, error) {
	rows, err := db.Query(ctx, `SELECT product_id, available_quantity FROM stocks WHERE product_id = ANY($1)`, productIDs)
	if err != nil {
		return nil, fmt.Errorf("query stocks: %w", err)
	}
	levels := make(map[int64]int, len(productIDs))
	var id int64
	var available int
	if _, err := pgx.ForEachRow(rows, []any{&id, &available}, func() error { levels[id] = available; return nil }); err != nil {
		return nil, fmt.Errorf("read stocks: %w", err)
	}
	return levels, nil
}

// EnsureStock creates an empty stock row if the product has none.
func (*Repository) EnsureStock(ctx context.Context, db DBTX, productID int64) error {
	if _, err := db.Exec(ctx, `INSERT INTO stocks (product_id) VALUES ($1) ON CONFLICT (product_id) DO NOTHING`, productID); err != nil {
		return fmt.Errorf("ensure stock row: %w", err)
	}
	return nil
}

// AddAvailable changes the available quantity, or returns model.ErrStockWouldBeNegative.
func (*Repository) AddAvailable(ctx context.Context, db DBTX, productID int64, delta int) (model.StockLevel, error) {
	level := model.StockLevel{ProductID: productID}
	err := db.QueryRow(ctx, `
UPDATE stocks
SET available_quantity = available_quantity + $2, updated_at = now()
WHERE product_id = $1 AND available_quantity + $2 >= 0
RETURNING available_quantity, reserved_quantity`, productID, delta).Scan(&level.Available, &level.Reserved)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.StockLevel{}, model.ErrStockWouldBeNegative
	}
	if err != nil {
		return model.StockLevel{}, fmt.Errorf("adjust stock: %w", err)
	}
	return level, nil
}

// InsertAdjustment appends to the adjustment history.
func (*Repository) InsertAdjustment(ctx context.Context, db DBTX, a model.Adjustment) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generate adjustment id: %w", err)
	}
	_, err = db.Exec(ctx, `
INSERT INTO stock_adjustments (id, product_id, delta, reason, created_by) VALUES ($1, $2, $3, $4, $5)`,
		id, a.ProductID, a.Delta, a.Reason, a.CreatedBy)
	if err != nil {
		return fmt.Errorf("insert adjustment: %w", err)
	}
	return nil
}

// TakeStock moves stock from available to reserved. It returns false if there is not enough,
// or no stock row. The condition is part of the UPDATE, so there is no check-then-act race.
func (*Repository) TakeStock(ctx context.Context, db DBTX, item model.Item) (bool, error) {
	tag, err := db.Exec(ctx, `
UPDATE stocks
SET available_quantity = available_quantity - $2,
    reserved_quantity  = reserved_quantity  + $2,
    updated_at         = now()
WHERE product_id = $1
  AND available_quantity >= $2`, item.ProductID, item.Quantity)
	if err != nil {
		return false, fmt.Errorf("take stock: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// StockExists reports whether the product has a stock row.
func (*Repository) StockExists(ctx context.Context, db DBTX, productID int64) (bool, error) {
	var exists bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stocks WHERE product_id = $1)`, productID).Scan(&exists); err != nil {
		return false, fmt.Errorf("check stock row: %w", err)
	}
	return exists, nil
}

// InsertReservation records the stock taken for an order.
func (*Repository) InsertReservation(ctx context.Context, db DBTX, orderID uuid.UUID, item model.Item) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generate reservation id: %w", err)
	}
	_, err = db.Exec(ctx, `
INSERT INTO inventory_reservations (id, order_id, product_id, quantity, status) VALUES ($1, $2, $3, $4, 'RESERVED')`,
		id, orderID, item.ProductID, item.Quantity)
	if err != nil {
		return fmt.Errorf("insert reservation: %w", err)
	}
	return nil
}

// LockReservedStock locks the stock rows of an order in product_id order, the same order in
// which reservations take them. Without it, ReleaseStock could deadlock with a reservation.
func (*Repository) LockReservedStock(ctx context.Context, db DBTX, orderID uuid.UUID) error {
	_, err := db.Exec(ctx, `
SELECT product_id FROM stocks
WHERE product_id IN (SELECT product_id FROM inventory_reservations
                     WHERE order_id = $1 AND status = 'RESERVED')
ORDER BY product_id
FOR UPDATE`, orderID)
	if err != nil {
		return fmt.Errorf("lock reserved stock: %w", err)
	}
	return nil
}

// ReleaseStock returns everything an order still holds and reports how many products that was.
func (*Repository) ReleaseStock(ctx context.Context, db DBTX, orderID uuid.UUID) (int, error) {
	tag, err := db.Exec(ctx, `
WITH released AS (
    UPDATE inventory_reservations
    SET status = 'RELEASED', updated_at = now()
    WHERE order_id = $1 AND status = 'RESERVED'
    RETURNING product_id, quantity
)
UPDATE stocks s
SET available_quantity = s.available_quantity + r.quantity,
    reserved_quantity  = s.reserved_quantity  - r.quantity,
    updated_at         = now()
FROM released r
WHERE s.product_id = r.product_id`, orderID)
	if err != nil {
		return 0, fmt.Errorf("release stock: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// LockOrder serializes the handlers of one order until the end of the transaction. Without it,
// order.created could miss the tombstone that a parallel order.cancelled is about to commit.
func (*Repository) LockOrder(ctx context.Context, db DBTX, orderID uuid.UUID) error {
	if _, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, orderID.String()); err != nil {
		return fmt.Errorf("lock order: %w", err)
	}
	return nil
}

// InsertTombstone marks an order as cancelled, so a late order.created reserves nothing.
func (*Repository) InsertTombstone(ctx context.Context, db DBTX, orderID uuid.UUID) error {
	_, err := db.Exec(ctx, `INSERT INTO cancelled_orders (order_id) VALUES ($1) ON CONFLICT (order_id) DO NOTHING`, orderID)
	if err != nil {
		return fmt.Errorf("insert tombstone: %w", err)
	}
	return nil
}

// IsCancelled reports whether the order has a tombstone.
func (*Repository) IsCancelled(ctx context.Context, db DBTX, orderID uuid.UUID) (bool, error) {
	var cancelled bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cancelled_orders WHERE order_id = $1)`, orderID).Scan(&cancelled)
	if err != nil {
		return false, fmt.Errorf("check tombstone: %w", err)
	}
	return cancelled, nil
}
