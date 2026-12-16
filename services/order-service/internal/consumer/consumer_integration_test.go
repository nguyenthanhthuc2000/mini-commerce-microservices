//go:build integration

package consumer_test

import (
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/consumer"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/model"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/repository"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/service"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/testdb"
)

const userID = 7

func setup(t *testing.T) (messaging.Handler, *service.Orders, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.New(t)
	orders := service.NewOrders(pool, repository.New(), nil)
	return consumer.New(orders), orders, pool
}

func insertOrder(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(t.Context(), `
INSERT INTO orders (id, order_code, user_id, status, total_amount, idempotency_key, request_hash)
VALUES ($1, $2, $3, 'PENDING', 1000, $2, 'hash')`, id, id.String()[:18], userID)
	require.NoError(t, err)
	return id
}

func reserved(t *testing.T, order uuid.UUID) *messaging.Envelope {
	t.Helper()
	e, err := messaging.NewEnvelope(messaging.EventInventoryReserved, "corr", messaging.InventoryReserved{OrderID: order})
	require.NoError(t, err)
	return &e
}

func reservationFailed(t *testing.T, order uuid.UUID, reason string) *messaging.Envelope {
	t.Helper()
	e, err := messaging.NewEnvelope(messaging.EventReservationFailed, "corr", messaging.ReservationFailed{OrderID: order, Reason: reason, ProductID: 1})
	require.NoError(t, err)
	return &e
}

func requireStatus(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, status, reason string) {
	t.Helper()
	var s, r string
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT status, COALESCE(reject_reason, '') FROM orders WHERE id = $1`, id).Scan(&s, &r))
	require.Equal(t, [2]string{status, reason}, [2]string{s, r})
}

func TestReplies_MoveAPendingOrderOnce(t *testing.T) {
	handle, _, pool := setup(t)
	first, second := insertOrder(t, pool), insertOrder(t, pool)
	event := reserved(t, first)
	for range 2 { // delivered twice
		require.NoError(t, handle(t.Context(), event))
	}
	requireStatus(t, pool, first, "CONFIRMED", "")
	require.Equal(t, 1, testdb.Count(t, pool, `SELECT count(*) FROM processed_events`))

	require.NoError(t, handle(t.Context(), reservationFailed(t, second, "INSUFFICIENT_STOCK")))
	requireStatus(t, pool, second, "REJECTED", "INSUFFICIENT_STOCK")
	require.NoError(t, handle(t.Context(), reserved(t, second)))
	requireStatus(t, pool, second, "REJECTED", "INSUFFICIENT_STOCK")
}

func TestLateReply_DoesNotChangeACancelledOrder(t *testing.T) {
	handle, orders, pool := setup(t)
	id := insertOrder(t, pool)
	_, err := orders.Cancel(t.Context(), userID, id)
	require.NoError(t, err)
	require.NoError(t, handle(t.Context(), reserved(t, id)))
	requireStatus(t, pool, id, "CANCELLED", "")
}

func TestCancelAndReplyInParallel_EndCancelledWithOneEvent(t *testing.T) {
	handle, orders, pool := setup(t)
	for range 20 {
		id := insertOrder(t, pool)
		event := reserved(t, id)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for _, run := range []func() error{
			func() error { return handle(t.Context(), event) },
			func() error { _, err := orders.Cancel(t.Context(), userID, id); return err },
			func() error { _, err := orders.Cancel(t.Context(), userID, id); return err },
		} {
			wg.Go(func() {
				<-start
				if err := run(); err != nil {
					t.Error(err)
				}
			})
		}
		close(start)
		wg.Wait()
		requireStatus(t, pool, id, "CANCELLED", "")
		require.Equal(t, 1, testdb.Count(t, pool, `SELECT count(*) FROM outbox_events WHERE aggregate_id = $1`, id))
	}
}

func TestExpirePending_RejectsOldOrdersOnceAcrossReplicas(t *testing.T) {
	handle, orders, pool := setup(t)
	_, err := pool.Exec(t.Context(), `
INSERT INTO orders (id, order_code, user_id, status, total_amount, idempotency_key, request_hash, correlation_id, created_at)
SELECT gen_random_uuid(), 'old-' || n, 7, 'PENDING', 1, 'old-' || n, 'hash', 'corr-old', now() - interval '121 seconds'
FROM generate_series(1, 250) n`)
	require.NoError(t, err)
	recent, confirmed := insertOrder(t, pool), insertOrder(t, pool)
	_, err = pool.Exec(t.Context(), `UPDATE orders SET status = 'CONFIRMED', created_at = now() - interval '1 hour' WHERE id = $1`, confirmed)
	require.NoError(t, err)

	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			<-start
			if err := orders.ExpirePending(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()
	require.Equal(t, 250, testdb.Count(t, pool, `SELECT count(*) FROM orders WHERE status = 'REJECTED' AND reject_reason = 'TIMEOUT'`))
	require.Equal(t, 250, testdb.Count(t, pool, `
SELECT count(DISTINCT aggregate_id) FROM outbox_events
WHERE routing_key = 'order.cancelled' AND payload->'data'->>'reason' = 'TIMEOUT' AND correlation_id = 'corr-old'`))
	require.Equal(t, 250, testdb.Count(t, pool, `SELECT count(*) FROM outbox_events`))
	requireStatus(t, pool, recent, "PENDING", "")
	requireStatus(t, pool, confirmed, "CONFIRMED", "")

	var late uuid.UUID
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT id FROM orders WHERE reject_reason = 'TIMEOUT' LIMIT 1`).Scan(&late))
	require.NoError(t, handle(t.Context(), reserved(t, late)))
	requireStatus(t, pool, late, "REJECTED", "TIMEOUT")
}

func TestInvalidEvents_ArePermanent(t *testing.T) {
	handle, _, pool := setup(t)
	id := insertOrder(t, pool)
	unknown := reserved(t, id)
	unknown.EventType = "inventory.other"
	broken := reserved(t, id)
	broken.Data = []byte(`{"order_id":5}`)
	for _, event := range []*messaging.Envelope{unknown, broken, reserved(t, uuid.Nil), reservationFailed(t, id, string(model.StatusPending))} {
		var permanent *messaging.PermanentError
		require.ErrorAs(t, handle(t.Context(), event), &permanent)
	}
	requireStatus(t, pool, id, "PENDING", "")
}
