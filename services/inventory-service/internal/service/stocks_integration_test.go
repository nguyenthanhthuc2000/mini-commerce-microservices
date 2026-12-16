//go:build integration

package service_test

import (
	"context"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/model"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/repository"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/service"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/testdb"
)

func setup(t *testing.T, stock map[int64]int) (*service.Stocks, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.New(t)
	stocks := service.NewStocks(pool, repository.New())
	for id, quantity := range stock {
		_, err := stocks.Adjust(t.Context(), model.Adjustment{ProductID: id, Delta: quantity, Reason: "test", CreatedBy: 1})
		require.NoError(t, err)
	}
	return stocks, pool
}

func reserve(ctx context.Context, pool *pgxpool.Pool, s *service.Stocks, order uuid.UUID, items ...model.Item) (*model.ReservationFailure, error) {
	var failure *model.ReservationFailure
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
		failure, err = s.Reserve(ctx, tx, order, items)
		return err
	})
	return failure, err
}

func release(ctx context.Context, pool *pgxpool.Pool, s *service.Stocks, order uuid.UUID) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return s.Release(ctx, tx, order) })
}

func requireStock(t *testing.T, pool *pgxpool.Pool, product int64, available, reserved int) {
	t.Helper()
	var a, r int
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT available_quantity, reserved_quantity FROM stocks WHERE product_id = $1`, product).Scan(&a, &r))
	require.Equal(t, [2]int{available, reserved}, [2]int{a, r}, "available, reserved of product %d", product)
}

// requireInvariants runs both queries of docs/database-schema.md §4.
func requireInvariants(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	require.Zero(t, testdb.Count(t, pool, `SELECT count(*) FROM (
SELECT s.product_id FROM stocks s
LEFT JOIN inventory_reservations r ON r.product_id = s.product_id AND r.status = 'RESERVED'
GROUP BY s.product_id, s.reserved_quantity
HAVING s.reserved_quantity <> COALESCE(SUM(r.quantity), 0)) x`), "reserved = sum of reservations")
	require.Zero(t, testdb.Count(t, pool, `SELECT count(*) FROM (
SELECT s.product_id FROM stocks s
LEFT JOIN stock_adjustments a ON a.product_id = s.product_id
GROUP BY s.product_id, s.available_quantity, s.reserved_quantity
HAVING s.available_quantity + s.reserved_quantity <> COALESCE(SUM(a.delta), 0)) x`), "available + reserved = sum of adjustments")
}

func TestReserve_Concurrent_NeverOversells(t *testing.T) {
	stocks, pool := setup(t, map[int64]int{101: 10})
	var succeeded, failed atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			<-start
			failure, err := reserve(t.Context(), pool, stocks, uuid.New(), model.Item{ProductID: 101, Quantity: 1})
			switch {
			case err != nil:
				t.Errorf("reserve: %v", err)
			case failure == nil:
				succeeded.Add(1)
			case failure.Reason == model.ReasonInsufficientStock:
				failed.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	require.Equal(t, int32(10), succeeded.Load())
	require.Equal(t, int32(90), failed.Load())
	requireStock(t, pool, 101, 0, 10)
	requireInvariants(t, pool)
}

func TestReserve_OneItemFails_ReservesNothingAndKeepsTransactionUsable(t *testing.T) {
	for name, tc := range map[string]struct {
		second model.Item
		want   model.ReservationFailure
	}{
		"not enough stock": {model.Item{ProductID: 102, Quantity: 6}, model.ReservationFailure{ProductID: 102, Reason: model.ReasonInsufficientStock}},
		"no stock row":     {model.Item{ProductID: 999, Quantity: 1}, model.ReservationFailure{ProductID: 999, Reason: model.ReasonProductNotFound}},
	} {
		t.Run(name, func(t *testing.T) {
			stocks, pool := setup(t, map[int64]int{101: 5, 102: 5})
			order := uuid.New()
			err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
				failure, err := stocks.Reserve(t.Context(), tx, order, []model.Item{tc.second, {ProductID: 101, Quantity: 1}})
				if err != nil {
					return err
				}
				require.Equal(t, &tc.want, failure)
				// The consumer writes its reply in this same transaction
				_, err = tx.Exec(t.Context(), `INSERT INTO cancelled_orders (order_id) VALUES ($1)`, order)
				return err
			})
			require.NoError(t, err)
			require.Equal(t, 1, testdb.Count(t, pool, `SELECT count(*) FROM cancelled_orders`))
			require.Zero(t, testdb.Count(t, pool, `SELECT count(*) FROM inventory_reservations`))
			requireStock(t, pool, 101, 5, 0)
			requireInvariants(t, pool)
		})
	}
}

func TestRelease_ReturnsStockOnce(t *testing.T) {
	stocks, pool := setup(t, map[int64]int{101: 5, 102: 5})
	order, other := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{order, other} {
		failure, err := reserve(t.Context(), pool, stocks, id, model.Item{ProductID: 102, Quantity: 2}, model.Item{ProductID: 101, Quantity: 1})
		require.NoError(t, err)
		require.Nil(t, failure)
	}
	requireStock(t, pool, 102, 1, 4)
	require.NoError(t, release(t.Context(), pool, stocks, order))
	require.NoError(t, release(t.Context(), pool, stocks, order), "releasing again changes nothing")
	require.NoError(t, release(t.Context(), pool, stocks, uuid.New()), "unknown order")
	requireStock(t, pool, 101, 4, 1)
	requireStock(t, pool, 102, 3, 2)
	requireInvariants(t, pool)
}

func TestReserveAndRelease_SharedProducts_NoDeadlock(t *testing.T) {
	const products, workers, rounds = 8, 20, 25
	stock := map[int64]int{}
	for id := range int64(products) {
		stock[id+1] = 1000
	}
	stocks, pool := setup(t, stock)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			<-start
			for range rounds {
				order := uuid.New()
				var items []model.Item
				for _, i := range rand.Perm(products) { // every order lists the products differently
					items = append(items, model.Item{ProductID: int64(i + 1), Quantity: 1})
				}
				if failure, err := reserve(t.Context(), pool, stocks, order, items...); err != nil || failure != nil {
					t.Errorf("reserve: %v %v", failure, err)
					return
				}
				if err := release(t.Context(), pool, stocks, order); err != nil {
					t.Errorf("release: %v", err)
					return
				}
			}
		})
	}
	close(start)
	wg.Wait()
	for id := range stock {
		requireStock(t, pool, id, 1000, 0)
	}
	requireInvariants(t, pool)
}

func TestAdjust_Concurrent_NeverGoesNegative(t *testing.T) {
	stocks, pool := setup(t, map[int64]int{101: 10})
	var succeeded atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			<-start
			_, err := stocks.Adjust(t.Context(), model.Adjustment{ProductID: 101, Delta: -1, Reason: "test", CreatedBy: 1})
			if err == nil {
				succeeded.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	require.Equal(t, int32(10), succeeded.Load())
	requireStock(t, pool, 101, 0, 0)
	requireInvariants(t, pool)
}

// The concurrent test above only deadlocks if PostgreSQL happens to pick an unlucky row order.
// This one fixes the order: the reservations are stored as product 2, then 1.
func TestRelease_LocksProductsInAscendingOrder(t *testing.T) {
	stocks, pool := setup(t, map[int64]int{1: 5, 2: 5})
	order := uuid.New()
	for _, id := range []int64{2, 1} {
		failure, err := reserve(t.Context(), pool, stocks, uuid.New(), model.Item{ProductID: id, Quantity: 1})
		require.NoError(t, err)
		require.Nil(t, failure)
	}
	_, err := pool.Exec(t.Context(), `UPDATE inventory_reservations SET order_id = $1`, order)
	require.NoError(t, err)

	blocker, err := pool.Begin(t.Context())
	require.NoError(t, err)
	// Without this, a failing assertion would leave the lock held and the test hanging
	defer func() { _ = blocker.Rollback(context.WithoutCancel(t.Context())) }()
	_, err = blocker.Exec(t.Context(), `SELECT 1 FROM stocks WHERE product_id = 1 FOR UPDATE`)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- release(t.Context(), pool, stocks, order) }()
	require.Eventually(t, func() bool {
		return testdb.Count(t, pool, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 1
	}, 10*time.Second, 10*time.Millisecond, "release must wait for product 1")

	// While it waits for product 1 it must not hold product 2 yet
	_, err = pool.Exec(t.Context(), `SELECT 1 FROM stocks WHERE product_id = 2 FOR UPDATE NOWAIT`)
	require.NoError(t, err)

	require.NoError(t, blocker.Commit(t.Context()))
	require.NoError(t, <-done)
	requireStock(t, pool, 1, 5, 0)
	requireStock(t, pool, 2, 5, 0)
}
