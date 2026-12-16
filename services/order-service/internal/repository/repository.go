// Package repository contains the SQL of the Order Service. It never begins or commits transactions.
package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/model"
)

// DBTX is satisfied by both a pool and a transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Repository reads and writes orders.
type Repository struct{}

// New returns a Repository.
func New() *Repository { return &Repository{} }

// NextOrderNumber returns the next value for an order code.
func (*Repository) NextOrderNumber(ctx context.Context, db DBTX) (int64, error) {
	var n int64
	if err := db.QueryRow(ctx, `SELECT nextval('order_code_seq')`).Scan(&n); err != nil {
		return 0, fmt.Errorf("next order number: %w", err)
	}
	return n, nil
}

const insertOrder = `
INSERT INTO orders (id, order_code, user_id, status, total_amount, idempotency_key, request_hash, correlation_id, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
ON CONFLICT (user_id, idempotency_key) DO NOTHING`

// InsertOrder stores the order. It returns false if the user already used the idempotency key.
func (*Repository) InsertOrder(ctx context.Context, db DBTX, o *model.Order) (bool, error) {
	tag, err := db.Exec(ctx, insertOrder, o.ID, o.Code, o.UserID, string(o.Status), o.TotalAmount,
		o.IdempotencyKey, o.RequestHash, o.CorrelationID, o.CreatedAt)
	if err != nil {
		return false, fmt.Errorf("insert order: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

const insertItems = `
INSERT INTO order_items (id, order_id, product_id, product_name, unit_price, quantity, subtotal)
SELECT i.id, $1, i.product_id, i.product_name, i.unit_price, i.quantity, i.subtotal
FROM unnest($2::uuid[], $3::bigint[], $4::text[], $5::bigint[], $6::int[], $7::bigint[])
     AS i(id, product_id, product_name, unit_price, quantity, subtotal)`

// InsertItems stores the items of an order.
func (*Repository) InsertItems(ctx context.Context, db DBTX, orderID uuid.UUID, items []model.OrderItem) error {
	n := len(items)
	ids, products, names := make([]uuid.UUID, n), make([]int64, n), make([]string, n)
	prices, quantities, subtotals := make([]int64, n), make([]int, n), make([]int64, n)
	for i, item := range items {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("generate item id: %w", err)
		}
		ids[i], products[i], names[i] = id, item.ProductID, item.ProductName
		prices[i], quantities[i], subtotals[i] = item.UnitPrice, item.Quantity, item.Subtotal
	}
	if _, err := db.Exec(ctx, insertItems, orderID, ids, products, names, prices, quantities, subtotals); err != nil {
		return fmt.Errorf("insert order items: %w", err)
	}
	return nil
}

// Confirm moves a PENDING order to CONFIRMED. False means the order was no longer PENDING.
func (*Repository) Confirm(ctx context.Context, db DBTX, id uuid.UUID) (bool, error) {
	return changeStatus(ctx, db, `
UPDATE orders SET status = 'CONFIRMED', updated_at = now() WHERE id = $1 AND status = 'PENDING'`, id)
}

// Reject moves a PENDING order to REJECTED. False means the order was no longer PENDING.
func (*Repository) Reject(ctx context.Context, db DBTX, id uuid.UUID, reason model.RejectReason) (bool, error) {
	return changeStatus(ctx, db, `
UPDATE orders SET status = 'REJECTED', reject_reason = $2, updated_at = now() WHERE id = $1 AND status = 'PENDING'`,
		id, string(reason))
}

// Cancel moves the user's PENDING or CONFIRMED order to CANCELLED. False means there is none.
func (*Repository) Cancel(ctx context.Context, db DBTX, userID int64, id uuid.UUID) (bool, error) {
	return changeStatus(ctx, db, `
UPDATE orders SET status = 'CANCELLED', updated_at = now()
WHERE id = $1 AND user_id = $2 AND status IN ('PENDING', 'CONFIRMED')`, id, userID)
}

// ExpiredOrder is an order that waited too long for Inventory.
type ExpiredOrder struct {
	ID            uuid.UUID
	CorrelationID string
}

// ExpirePending rejects the oldest orders that are PENDING for more than 2 minutes. Several
// replicas can call it at once: each skips the orders another one is working on.
func (*Repository) ExpirePending(ctx context.Context, db DBTX, limit int) ([]ExpiredOrder, error) {
	rows, err := db.Query(ctx, `
UPDATE orders SET status = 'REJECTED', reject_reason = $1, updated_at = now()
WHERE status = 'PENDING' AND id IN (
    SELECT id FROM orders
    WHERE status = 'PENDING' AND created_at < now() - interval '2 minutes'
    ORDER BY created_at
    LIMIT $2
    FOR UPDATE SKIP LOCKED)
RETURNING id, COALESCE(correlation_id, '') AS correlation_id`, string(model.RejectTimeout), limit)
	if err != nil {
		return nil, fmt.Errorf("expire orders: %w", err)
	}
	expired, err := pgx.CollectRows(rows, pgx.RowToStructByName[ExpiredOrder])
	if err != nil {
		return nil, fmt.Errorf("read expired orders: %w", err)
	}
	return expired, nil
}

func changeStatus(ctx context.Context, db DBTX, sql string, args ...any) (bool, error) {
	tag, err := db.Exec(ctx, sql, args...)
	if err != nil {
		return false, fmt.Errorf("change order status: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

type orderRow struct {
	ID             uuid.UUID
	OrderCode      string
	UserID         int64
	Status         string
	RejectReason   *string
	TotalAmount    int64
	IdempotencyKey string
	RequestHash    string
	CorrelationID  *string
	CreatedAt      time.Time
}

const selectOrder = `
SELECT id, order_code, user_id, status, reject_reason, total_amount, idempotency_key, request_hash, correlation_id, created_at
FROM orders `

// FindByIdempotencyKey returns the order created with the key, or model.ErrOrderNotFound.
func (r *Repository) FindByIdempotencyKey(ctx context.Context, db DBTX, userID int64, key string) (*model.Order, error) {
	return r.findOne(ctx, db, selectOrder+`WHERE user_id = $1 AND idempotency_key = $2`, userID, key)
}

// FindForUser returns an order of the user, or model.ErrOrderNotFound.
func (r *Repository) FindForUser(ctx context.Context, db DBTX, userID int64, id uuid.UUID) (*model.Order, error) {
	return r.findOne(ctx, db, selectOrder+`WHERE user_id = $1 AND id = $2`, userID, id)
}

// FindAny returns an order of any user, or model.ErrOrderNotFound.
func (r *Repository) FindAny(ctx context.Context, db DBTX, id uuid.UUID) (*model.Order, error) {
	return r.findOne(ctx, db, selectOrder+`WHERE id = $1`, id)
}

func (r *Repository) findOne(ctx context.Context, db DBTX, sql string, args ...any) (*model.Order, error) {
	orders, err := r.findMany(ctx, db, sql, args...)
	if err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return nil, model.ErrOrderNotFound
	}
	return &orders[0], nil
}

// ListForUser returns one page of the user's orders, newest first, and the total count.
func (r *Repository) ListForUser(ctx context.Context, db DBTX, userID int64, limit, offset int) ([]model.Order, int64, error) {
	var total int64
	if err := db.QueryRow(ctx, `SELECT count(*) FROM orders WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count orders: %w", err)
	}
	orders, err := r.findMany(ctx, db,
		selectOrder+`WHERE user_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`, userID, limit, offset)
	return orders, total, err
}

// ListAll returns one page of the orders of all users, newest first, and the total count. An empty
// status means every status.
func (r *Repository) ListAll(ctx context.Context, db DBTX, status model.OrderStatus, limit, offset int) ([]model.Order, int64, error) {
	filter, args := "", []any{}
	if status != "" {
		filter, args = `WHERE status = $1 `, []any{string(status)}
	}
	var total int64
	if err := db.QueryRow(ctx, `SELECT count(*) FROM orders `+filter, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count orders: %w", err)
	}
	page := fmt.Sprintf(`ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	orders, err := r.findMany(ctx, db, selectOrder+filter+page, append(args, limit, offset)...)
	return orders, total, err
}

func (r *Repository) findMany(ctx context.Context, db DBTX, sql string, args ...any) ([]model.Order, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("query orders: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[orderRow])
	if err != nil {
		return nil, fmt.Errorf("read orders: %w", err)
	}
	orders := make([]model.Order, len(found))
	ids := make([]uuid.UUID, len(found))
	index := make(map[uuid.UUID]int, len(found))
	for i := range found {
		row := &found[i]
		orders[i] = model.Order{
			ID: row.ID, Code: row.OrderCode, UserID: row.UserID, Status: model.OrderStatus(row.Status),
			RejectReason: row.RejectReason, TotalAmount: row.TotalAmount, IdempotencyKey: row.IdempotencyKey,
			RequestHash: row.RequestHash, CreatedAt: row.CreatedAt,
		}
		if row.CorrelationID != nil {
			orders[i].CorrelationID = *row.CorrelationID
		}
		ids[i], index[row.ID] = row.ID, i
	}
	if len(orders) == 0 {
		return orders, nil
	}
	return orders, r.loadItems(ctx, db, ids, func(id uuid.UUID, item model.OrderItem) {
		o := &orders[index[id]]
		o.Items = append(o.Items, item)
	})
}

// loadItems reads the items of all orders with one query.
func (*Repository) loadItems(ctx context.Context, db DBTX, ids []uuid.UUID, add func(uuid.UUID, model.OrderItem)) error {
	rows, err := db.Query(ctx, `
SELECT order_id, product_id, product_name, unit_price, quantity, subtotal
FROM order_items WHERE order_id = ANY($1) ORDER BY product_id`, ids)
	if err != nil {
		return fmt.Errorf("query order items: %w", err)
	}
	var id uuid.UUID
	var item model.OrderItem
	_, err = pgx.ForEachRow(rows,
		[]any{&id, &item.ProductID, &item.ProductName, &item.UnitPrice, &item.Quantity, &item.Subtotal},
		func() error { add(id, item); return nil })
	if err != nil {
		return fmt.Errorf("read order items: %w", err)
	}
	return nil
}
