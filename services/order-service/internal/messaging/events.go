package messaging

import "github.com/google/uuid"

const producer = "order-service"

// Queue is the queue this service consumes.
const Queue = "order.inventory-events"

// Event types, which are also the routing keys.
const (
	EventOrderCreated      = "order.created"
	EventOrderCancelled    = "order.cancelled"
	EventInventoryReserved = "inventory.reserved"
	EventReservationFailed = "inventory.reservation_failed"
)

// Reasons in order.cancelled: the customer cancelled, or Inventory did not answer in time.
const (
	CancelReasonUser    = "USER_CANCELLED"
	CancelReasonTimeout = "TIMEOUT"
)

// OrderItem is one product in an event.
type OrderItem struct {
	ProductID int64 `json:"product_id"`
	Quantity  int   `json:"quantity"`
}

// OrderCreated is the data of order.created v1.
type OrderCreated struct {
	OrderID uuid.UUID   `json:"order_id"`
	UserID  int64       `json:"user_id"`
	Items   []OrderItem `json:"items"`
}

// OrderCancelled is the data of order.cancelled v1.
type OrderCancelled struct {
	OrderID uuid.UUID `json:"order_id"`
	Reason  string    `json:"reason"`
}

// InventoryReserved is the data of inventory.reserved v1.
type InventoryReserved struct {
	OrderID uuid.UUID   `json:"order_id"`
	Items   []OrderItem `json:"items"`
}

// ReservationFailed is the data of inventory.reservation_failed v1.
type ReservationFailed struct {
	OrderID   uuid.UUID `json:"order_id"`
	Reason    string    `json:"reason"`
	ProductID int64     `json:"product_id"`
}
