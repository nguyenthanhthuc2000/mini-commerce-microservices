// Package service holds the business logic and owns the transactions.
package service

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/logger"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/model"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/repository"
)

// DB is the connection pool.
type DB interface {
	repository.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Repository is the storage the service needs.
type Repository interface {
	NextOrderNumber(ctx context.Context, db repository.DBTX) (int64, error)
	InsertOrder(ctx context.Context, db repository.DBTX, o *model.Order) (bool, error)
	InsertItems(ctx context.Context, db repository.DBTX, orderID uuid.UUID, items []model.OrderItem) error
	InsertOutbox(ctx context.Context, db repository.DBTX, orderID uuid.UUID, event *messaging.Envelope) error
	MarkProcessed(ctx context.Context, db repository.DBTX, event *messaging.Envelope) (bool, error)
	Confirm(ctx context.Context, db repository.DBTX, id uuid.UUID) (bool, error)
	Reject(ctx context.Context, db repository.DBTX, id uuid.UUID, reason model.RejectReason) (bool, error)
	Cancel(ctx context.Context, db repository.DBTX, userID int64, id uuid.UUID) (bool, error)
	ExpirePending(ctx context.Context, db repository.DBTX, limit int) ([]repository.ExpiredOrder, error)
	FindByIdempotencyKey(ctx context.Context, db repository.DBTX, userID int64, key string) (*model.Order, error)
	FindForUser(ctx context.Context, db repository.DBTX, userID int64, id uuid.UUID) (*model.Order, error)
	ListForUser(ctx context.Context, db repository.DBTX, userID int64, limit, offset int) ([]model.Order, int64, error)
	FindAny(ctx context.Context, db repository.DBTX, id uuid.UUID) (*model.Order, error)
	ListAll(ctx context.Context, db repository.DBTX, status model.OrderStatus, limit, offset int) ([]model.Order, int64, error)
}

// Catalog looks products up in the Product Service.
type Catalog interface {
	GetProducts(ctx context.Context, ids []int64) (map[int64]model.Product, error)
}

// Orders implements the order use cases.
type Orders struct {
	db      DB
	repo    Repository
	catalog Catalog
}

// NewOrders wires the service.
func NewOrders(db DB, repo Repository, catalog Catalog) *Orders {
	return &Orders{db: db, repo: repo, catalog: catalog}
}

// errKeyTaken means a concurrent request with the same idempotency key won the insert.
var errKeyTaken = errors.New("idempotency key taken")

// Create stores a PENDING order and its order.created event. Repeating a request with the same
// key returns the order that already exists.
func (s *Orders) Create(ctx context.Context, userID int64, key string, requested []model.RequestedItem) (*model.Order, error) {
	items := slices.Clone(requested)
	slices.SortFunc(items, func(a, b model.RequestedItem) int { return cmp.Compare(a.ProductID, b.ProductID) })
	hash := requestHash(items)

	// Before calling Product, so that a retry works even while Product is down
	existing, err := s.existing(ctx, userID, key, hash)
	if err == nil || !errors.Is(err, model.ErrOrderNotFound) {
		return existing, err
	}

	order, err := s.price(ctx, items)
	if err != nil {
		return nil, err
	}
	order.UserID, order.IdempotencyKey, order.RequestHash = userID, key, hash
	order.CorrelationID = logger.CorrelationID(ctx)

	err = s.withTx(ctx, func(tx pgx.Tx) error { return s.store(ctx, tx, order) })
	if errors.Is(err, errKeyTaken) {
		return s.existing(ctx, userID, key, hash)
	}
	if err != nil {
		return nil, err
	}
	logger.From(ctx).InfoContext(ctx, "order created", "order_id", order.ID, "total_amount", order.TotalAmount)
	return order, nil
}

// Get returns an order of the user.
func (s *Orders) Get(ctx context.Context, userID int64, id uuid.UUID) (*model.Order, error) {
	return s.repo.FindForUser(ctx, s.db, userID, id)
}

// List returns one page of the user's orders and the total count.
func (s *Orders) List(ctx context.Context, userID int64, page, perPage int) ([]model.Order, int64, error) {
	return s.repo.ListForUser(ctx, s.db, userID, perPage, (page-1)*perPage)
}

// GetAny returns an order of any user. For admins only.
func (s *Orders) GetAny(ctx context.Context, id uuid.UUID) (*model.Order, error) {
	return s.repo.FindAny(ctx, s.db, id)
}

// ListAll returns one page of all orders with the status, or of all orders if it is empty, and
// the total count. For admins only.
func (s *Orders) ListAll(ctx context.Context, status model.OrderStatus, page, perPage int) ([]model.Order, int64, error) {
	return s.repo.ListAll(ctx, s.db, status, perPage, (page-1)*perPage)
}

func (s *Orders) existing(ctx context.Context, userID int64, key, hash string) (*model.Order, error) {
	order, err := s.repo.FindByIdempotencyKey(ctx, s.db, userID, key)
	if err != nil {
		return nil, err
	}
	if order.RequestHash != hash {
		return nil, model.ErrIdempotencyKeyReused
	}
	return order, nil
}

// price builds the order from the current products. Names and prices never come from the client.
func (s *Orders) price(ctx context.Context, items []model.RequestedItem) (*model.Order, error) {
	ids := make([]int64, len(items))
	for i, item := range items {
		ids[i] = item.ProductID
	}
	products, err := s.catalog.GetProducts(ctx, ids)
	if err != nil {
		return nil, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generate order id: %w", err)
	}
	// PostgreSQL stores microseconds: truncate so a replay returns the same value
	order := &model.Order{ID: id, Status: model.StatusPending, CreatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	for _, item := range items {
		p, found := products[item.ProductID]
		if !found || !p.Active {
			return nil, &model.ProductError{ProductID: item.ProductID, Inactive: found}
		}
		subtotal := p.Price * int64(item.Quantity)
		order.Items = append(order.Items, model.OrderItem{
			ProductID: p.ID, ProductName: p.Name, UnitPrice: p.Price, Quantity: item.Quantity, Subtotal: subtotal,
		})
		order.TotalAmount += subtotal
	}
	return order, nil
}

func (s *Orders) store(ctx context.Context, tx pgx.Tx, order *model.Order) error {
	number, err := s.repo.NextOrderNumber(ctx, tx)
	if err != nil {
		return err
	}
	order.Code = fmt.Sprintf("ORD-%s-%06d", order.CreatedAt.Format("20060102"), number)

	inserted, err := s.repo.InsertOrder(ctx, tx, order)
	if err != nil {
		return err
	}
	if !inserted {
		return errKeyTaken
	}
	if err := s.repo.InsertItems(ctx, tx, order.ID, order.Items); err != nil {
		return err
	}

	data := messaging.OrderCreated{OrderID: order.ID, UserID: order.UserID}
	for _, item := range order.Items {
		data.Items = append(data.Items, messaging.OrderItem{ProductID: item.ProductID, Quantity: item.Quantity})
	}
	event, err := messaging.NewEnvelope(messaging.EventOrderCreated, order.CorrelationID, data)
	if err != nil {
		return err
	}
	return s.repo.InsertOutbox(ctx, tx, order.ID, &event)
}

func (s *Orders) withTx(ctx context.Context, fn func(pgx.Tx) error) error {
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

// requestHash identifies the content of a request. The items must be sorted by product id.
func requestHash(items []model.RequestedItem) string {
	var b strings.Builder
	for _, item := range items {
		b.WriteString(strconv.FormatInt(item.ProductID, 10) + ":" + strconv.Itoa(item.Quantity) + ";")
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}
