package integration_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/require"
)

const soon = 15 * time.Second

func TestOrder_Succeeds_AndCancellingReturnsTheStock(t *testing.T) {
	product := newProduct(t, 5)
	placed := place(t, product, 2)
	require.Equal(t, "PENDING", placed.Status)
	awaitStatus(t, placed.ID, "CONFIRMED", soon)
	awaitStock(t, product, 3, 2)

	for range 2 {
		require.Equal(t, "CANCELLED", cancel(t, placed.ID).Status)
	}
	awaitStock(t, product, 5, 0)
	requireConsistent(t)
}

func TestOrder_WithoutEnoughStock_IsRejectedCompletely(t *testing.T) {
	plenty, scarce := newProduct(t, 5), newProduct(t, 1)
	placed := call[order](t, http.StatusAccepted, http.MethodPost, "/api/orders", customers[0], uuid.NewString(),
		map[string][]item{"items": {{plenty, 1}, {scarce, 2}}})
	rejected := awaitStatus(t, placed.ID, "REJECTED", soon)
	require.Equal(t, "INSUFFICIENT_STOCK", *rejected.RejectReason)
	awaitStock(t, plenty, 5, 0)
	requireError(t, http.StatusConflict, "ORDER_NOT_CANCELLABLE", http.MethodPost, "/api/orders/"+placed.ID.String()+"/cancel", customers[0], "", nil)

	unknown := awaitStatus(t, place(t, newProduct(t, 0), 1).ID, "REJECTED", soon)
	require.Equal(t, "PRODUCT_NOT_FOUND", *unknown.RejectReason)
}

func TestOrder_SentTwice_IsOneOrder(t *testing.T) {
	product, key := newProduct(t, 5), uuid.NewString()
	send := func(quantity, want int) order {
		return call[order](t, want, http.MethodPost, "/api/orders", customers[0], key, items(product, quantity))
	}
	first := send(1, http.StatusAccepted)
	require.Equal(t, first.ID, send(1, http.StatusAccepted).ID)
	requireError(t, http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", http.MethodPost, "/api/orders", customers[0], key, items(product, 2))
	awaitStatus(t, first.ID, "CONFIRMED", soon)
	awaitStock(t, product, 4, 1)
	requireError(t, http.StatusNotFound, "NOT_FOUND", http.MethodGet, "/api/orders/"+first.ID.String(), customers[1], "", nil)
}

// event reads a published event from an outbox.
func event(t *testing.T, db *pgxpool.Pool, id uuid.UUID, key string) (payload []byte) {
	t.Helper()
	require.NoError(t, db.QueryRow(t.Context(),
		`SELECT payload FROM outbox_events WHERE aggregate_id = $1 AND routing_key = $2`, id, key).Scan(&payload))
	return payload
}

func publish(t *testing.T, ch *amqp.Channel, key string, payload []byte) {
	t.Helper()
	require.NoError(t, ch.PublishWithContext(t.Context(), "commerce.events", key, true, false,
		amqp.Publishing{Type: key, DeliveryMode: amqp.Persistent, Body: payload}))
}

func TestEvents_DeliveredAgain_ChangeNothing(t *testing.T) {
	product, ch := newProduct(t, 5), openChannel(t)
	placed := place(t, product, 2)
	awaitStatus(t, placed.ID, "CONFIRMED", soon)
	created := event(t, orderDB, placed.ID, "order.created")
	reserved := event(t, stockDB, placed.ID, "inventory.reserved")
	for range 3 {
		publish(t, ch, "order.created", created)
	}
	awaitIdle(t, product)
	awaitStock(t, product, 3, 2)

	cancel(t, placed.ID)
	awaitStock(t, product, 5, 0)
	for range 3 {
		publish(t, ch, "inventory.reserved", reserved)
		publish(t, ch, "order.created", created)
		publish(t, ch, "order.cancelled", event(t, orderDB, placed.ID, "order.cancelled"))
	}
	awaitIdle(t, product)
	awaitStock(t, product, 5, 0)
	require.Equal(t, map[string]int{"CANCELLED": 1}, ordersByStatus(t, product))
	requireConsistent(t)
}

func TestCancelledBeforeCreated_ReservesNothing(t *testing.T) {
	product, ch, id := newProduct(t, 5), openChannel(t), uuid.NewString()
	envelope := func(kind, data string) []byte {
		return []byte(`{"event_id":"` + uuid.NewString() + `","event_type":"` + kind + `","version":1,"occurred_at":"2026-12-14T10:00:00Z",` +
			`"producer":"order-service","correlation_id":"reordered","data":` + data + `}`)
	}
	publish(t, ch, "order.cancelled", envelope("order.cancelled", `{"order_id":"`+id+`","reason":"USER_CANCELLED"}`))
	require.Eventually(t, func() bool {
		return count(t, stockDB, `SELECT count(*) FROM cancelled_orders WHERE order_id = $1`, id) == 1
	}, soon, 50*time.Millisecond)
	publish(t, ch, "order.created", envelope("order.created", `{"order_id":"`+id+`","user_id":1,"items":[{"product_id":`+itoa(product)+`,"quantity":1}]}`))
	awaitIdle(t, product)
	awaitStock(t, product, 5, 0)
	require.Zero(t, count(t, stockDB, `SELECT count(*) FROM inventory_reservations WHERE order_id = $1`, id))
	requireConsistent(t)
}

func TestAdmin_SeesOrdersAndProductsOfTheWholeShop(t *testing.T) {
	product := newProduct(t, 5)
	placed := place(t, product, 1)
	type owned struct {
		order
		UserID int64 `json:"user_id"`
	}
	path := "/api/admin/orders/" + placed.ID.String()
	require.Positive(t, call[owned](t, http.StatusOK, http.MethodGet, path, admin, "", nil).UserID)
	require.Equal(t, placed.ID, call[[]owned](t, http.StatusOK, http.MethodGet, "/api/admin/orders?per_page=1", admin, "", nil)[0].ID)

	hidden := "/api/admin/products/" + itoa(product)
	call[any](t, http.StatusOK, http.MethodDelete, "/api/products/"+itoa(product), admin, "", nil)
	requireError(t, http.StatusNotFound, "NOT_FOUND", http.MethodGet, "/api/products/"+itoa(product), "", "", nil)
	call[any](t, http.StatusOK, http.MethodGet, hidden, admin, "", nil)

	for _, p := range []string{path, hidden, "/api/admin/orders", "/api/admin/products"} {
		requireError(t, http.StatusForbidden, "FORBIDDEN", http.MethodGet, p, customers[0], "", nil)
	}
	awaitStatus(t, placed.ID, "CONFIRMED", soon)
}
