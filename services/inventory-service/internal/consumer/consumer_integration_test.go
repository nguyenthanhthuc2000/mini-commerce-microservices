//go:build integration

package consumer_test

import (
	"encoding/json"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/consumer"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/logger"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/model"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/repository"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/service"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/testdb"
)

// setup stocks product 1 and 2 with 10 units each.
func setup(t *testing.T) (messaging.Handler, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.New(t)
	stocks := service.NewStocks(pool, repository.New())
	for _, id := range []int64{1, 2} {
		_, err := stocks.Adjust(t.Context(), model.Adjustment{ProductID: id, Delta: 10, Reason: "test", CreatedBy: 1})
		require.NoError(t, err)
	}
	return consumer.New(stocks), pool
}

func created(t *testing.T, order uuid.UUID, items ...messaging.OrderItem) *messaging.Envelope {
	t.Helper()
	e, err := messaging.NewEnvelope(messaging.EventOrderCreated, "corr", messaging.OrderCreated{OrderID: order, UserID: 7, Items: items})
	require.NoError(t, err)
	return &e
}

func cancelled(t *testing.T, order uuid.UUID) *messaging.Envelope {
	t.Helper()
	e, err := messaging.NewEnvelope(messaging.EventOrderCancelled, "corr", messaging.OrderCancelled{OrderID: order, Reason: "USER_CANCELLED"})
	require.NoError(t, err)
	return &e
}

func item(product int64, quantity int) messaging.OrderItem {
	return messaging.OrderItem{ProductID: product, Quantity: quantity}
}

func requireStock(t *testing.T, pool *pgxpool.Pool, product int64, available, reserved int) {
	t.Helper()
	var a, r int
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT available_quantity, reserved_quantity FROM stocks WHERE product_id = $1`, product).Scan(&a, &r))
	require.Equal(t, [2]int{available, reserved}, [2]int{a, r}, "available, reserved of product %d", product)
}

// reply returns the single event in the outbox for an order.
func reply(t *testing.T, pool *pgxpool.Pool, order uuid.UUID) *messaging.Envelope {
	t.Helper()
	var payload []byte
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT payload FROM outbox_events WHERE aggregate_id = $1`, order).Scan(&payload))
	e, err := messaging.ParseEnvelope(payload)
	require.NoError(t, err)
	return e
}

func TestOrderCreated_DeliveredTwice_ReservesAndRepliesOnce(t *testing.T) {
	handle, pool := setup(t)
	order := uuid.New()
	event := created(t, order, item(2, 1), item(1, 2))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			<-start
			if err := handle(logger.WithCorrelationID(t.Context(), "corr"), event); err != nil {
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()
	requireStock(t, pool, 1, 8, 2)
	requireStock(t, pool, 2, 9, 1)
	require.Equal(t, 1, testdb.Count(t, pool, `SELECT count(*) FROM outbox_events`))
	answer := reply(t, pool, order)
	require.Equal(t, messaging.EventInventoryReserved, answer.EventType)
	require.Equal(t, "corr", answer.CorrelationID)
	var data messaging.InventoryReserved
	require.NoError(t, json.Unmarshal(answer.Data, &data))
	require.Equal(t, messaging.InventoryReserved{OrderID: order, Items: []messaging.OrderItem{item(2, 1), item(1, 2)}}, data)
}

func TestOrderCreated_NotReservable_RepliesWithTheReason(t *testing.T) {
	handle, pool := setup(t)
	for reason, missing := range map[string]messaging.OrderItem{"INSUFFICIENT_STOCK": item(2, 11), "PRODUCT_NOT_FOUND": item(99, 1)} {
		order := uuid.New()
		require.NoError(t, handle(t.Context(), created(t, order, item(1, 1), missing)))
		answer := reply(t, pool, order)
		require.Equal(t, messaging.EventReservationFailed, answer.EventType)
		var data messaging.ReservationFailed
		require.NoError(t, json.Unmarshal(answer.Data, &data))
		require.Equal(t, messaging.ReservationFailed{OrderID: order, Reason: reason, ProductID: missing.ProductID}, data)
		requireStock(t, pool, 1, 10, 0)
	}
}

func TestOrderCancelled_ReleasesOnce(t *testing.T) {
	handle, pool := setup(t)
	order := uuid.New()
	require.NoError(t, handle(t.Context(), created(t, order, item(1, 4))))
	requireStock(t, pool, 1, 6, 4)
	event := cancelled(t, order)
	require.NoError(t, handle(t.Context(), event))
	require.NoError(t, handle(t.Context(), event))
	require.NoError(t, handle(t.Context(), cancelled(t, order))) // another event for the same order
	requireStock(t, pool, 1, 10, 0)
}

func TestOrderCancelled_BeforeCreated_ReservesNothing(t *testing.T) {
	handle, pool := setup(t)
	order := uuid.New()
	require.NoError(t, handle(t.Context(), cancelled(t, order)))
	require.NoError(t, handle(t.Context(), created(t, order, item(1, 4))))
	requireStock(t, pool, 1, 10, 0)
	require.Zero(t, testdb.Count(t, pool, `SELECT (SELECT count(*) FROM inventory_reservations) + (SELECT count(*) FROM outbox_events)`))
}

func TestCreatedAndCancelledInParallel_EndAtTheInitialStock(t *testing.T) {
	handle, pool := setup(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 50 {
		order := uuid.New()
		for _, event := range []*messaging.Envelope{created(t, order, item(1, 1), item(2, 1)), cancelled(t, order)} {
			wg.Go(func() {
				<-start
				if err := handle(t.Context(), event); err != nil {
					t.Error(err)
				}
			})
		}
	}
	close(start)
	wg.Wait()
	requireStock(t, pool, 1, 10, 0)
	requireStock(t, pool, 2, 10, 0)
}

// The outcome of the parallel test above depends on timing. This one holds the cancellation open
// after its tombstone, the moment at which an unlocked order.created would reserve.
func TestOrderCreated_WaitsForACancellationInProgress(t *testing.T) {
	handle, pool := setup(t)
	order := uuid.New()
	repo := repository.New()
	tx, err := pool.Begin(t.Context())
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(t.Context()) }()
	require.NoError(t, repo.LockOrder(t.Context(), tx, order))
	require.NoError(t, repo.InsertTombstone(t.Context(), tx, order))

	event, done := created(t, order, item(1, 4)), make(chan error, 1)
	go func() { done <- handle(t.Context(), event) }()
	waiting := func() bool {
		return testdb.Count(t, pool, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted`) > 0 || len(done) > 0
	}
	for !waiting() { // bounded by the test timeout
	}
	require.NoError(t, tx.Commit(t.Context()))
	require.NoError(t, <-done)
	requireStock(t, pool, 1, 10, 0)
}

func TestInvalidEvents_ArePermanent(t *testing.T) {
	handle, pool := setup(t)
	id := uuid.New()
	unknown := created(t, id, item(1, 1))
	unknown.EventType = "order.other"
	broken := created(t, id, item(1, 1))
	broken.Data = []byte(`[]`)
	for _, event := range []*messaging.Envelope{
		unknown, broken, created(t, uuid.Nil, item(1, 1)), created(t, id), created(t, id, item(1, -5)), created(t, id, item(1, 0)),
		created(t, id, item(1, 1), item(1, 1)), created(t, id, item(0, 1)), cancelled(t, uuid.Nil),
	} {
		var permanent *messaging.PermanentError
		require.ErrorAs(t, handle(t.Context(), event), &permanent)
	}
	requireStock(t, pool, 1, 10, 0)
}
