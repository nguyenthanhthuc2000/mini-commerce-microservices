// Package model holds the domain types, statuses and errors of the Order Service.
package model

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// OrderStatus is the state of an order. See docs/architecture.md §5.4.
type OrderStatus string

// Order statuses.
const (
	StatusPending   OrderStatus = "PENDING"
	StatusConfirmed OrderStatus = "CONFIRMED"
	StatusRejected  OrderStatus = "REJECTED"
	StatusCancelled OrderStatus = "CANCELLED"
)

// Valid reports whether s is one of the statuses above.
func (s OrderStatus) Valid() bool {
	switch s {
	case StatusPending, StatusConfirmed, StatusRejected, StatusCancelled:
		return true
	}
	return false
}

// RejectReason tells the customer why an order was rejected.
type RejectReason string

// Reasons: the first two are sent by Inventory in inventory.reservation_failed.
const (
	RejectInsufficientStock RejectReason = "INSUFFICIENT_STOCK"
	RejectProductNotFound   RejectReason = "PRODUCT_NOT_FOUND"
	RejectTimeout           RejectReason = "TIMEOUT" // Inventory did not answer
)

// Order is an order with its items. Amounts are integer VND.
type Order struct {
	ID             uuid.UUID
	Code           string
	UserID         int64
	Status         OrderStatus
	RejectReason   *string
	TotalAmount    int64
	IdempotencyKey string
	RequestHash    string
	CorrelationID  string
	CreatedAt      time.Time
	Items          []OrderItem
}

// OrderItem is a snapshot of a product at the time of ordering.
type OrderItem struct {
	ProductID   int64
	ProductName string
	UnitPrice   int64
	Quantity    int
	Subtotal    int64
}

// RequestedItem is what a client asks for. It carries no price on purpose.
type RequestedItem struct {
	ProductID int64
	Quantity  int
}

// Product is the part of a Product Service record that an order needs.
type Product struct {
	ID     int64
	Name   string
	Price  int64
	Active bool
}

// Domain errors.
var (
	ErrOrderNotFound             = errors.New("order not found")
	ErrIdempotencyKeyReused      = errors.New("idempotency key was used with a different request")
	ErrNotCancellable            = errors.New("order can no longer be cancelled")
	ErrProductServiceUnavailable = errors.New("product service unavailable")
)

// ProductError reports a requested product that cannot be ordered.
type ProductError struct {
	ProductID int64
	Inactive  bool // false means the product does not exist
}

func (e *ProductError) Error() string {
	if e.Inactive {
		return "product is inactive"
	}
	return "product not found"
}
