// Package model holds the domain types and errors of the Inventory Service.
package model

import "errors"

// StockLevel is the stock of one product.
type StockLevel struct {
	ProductID int64
	Available int
	Reserved  int
}

// Item is a quantity of one product in an order.
type Item struct {
	ProductID int64
	Quantity  int
}

// Adjustment is a manual stock change by an admin.
type Adjustment struct {
	ProductID int64
	Delta     int
	Reason    string
	CreatedBy int64
}

// FailureReason tells why an order could not be reserved.
type FailureReason string

// Reasons sent in inventory.reservation_failed.
const (
	ReasonInsufficientStock FailureReason = "INSUFFICIENT_STOCK"
	ReasonProductNotFound   FailureReason = "PRODUCT_NOT_FOUND"
)

// ReservationFailure describes the first product that could not be reserved.
type ReservationFailure struct {
	ProductID int64
	Reason    FailureReason
}

// ErrStockWouldBeNegative rejects an adjustment below zero.
var ErrStockWouldBeNegative = errors.New("stock would become negative")
