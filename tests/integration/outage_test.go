package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

type answer struct {
	at     time.Time
	took   time.Duration
	status int // 0 = no answer
	id     uuid.UUID
}

// traffic places orders of 1 unit from several customers until stop is called.
func traffic(t *testing.T, product int64, clients int) (stop func() []answer) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	var mu sync.Mutex
	var answers []answer
	var wg sync.WaitGroup
	for i := range clients {
		wg.Go(func() {
			for ctx.Err() == nil {
				start := time.Now()
				// A request under way gets its answer even after stop
				status, body, _ := request(context.WithoutCancel(ctx), http.MethodPost, "/api/orders", customers[i%len(customers)], uuid.NewString(), items(product, 1))
				a := answer{at: start, took: time.Since(start), status: status}
				if status == http.StatusAccepted {
					var envelope struct {
						Data order `json:"data"`
					}
					_ = json.Unmarshal(body, &envelope)
					a.id = envelope.Data.ID
				}
				mu.Lock()
				answers = append(answers, a)
				mu.Unlock()
				time.Sleep(50 * time.Millisecond)
			}
		})
	}
	return func() []answer {
		cancel()
		wg.Wait()
		return answers
	}
}

func byStatus(answers []answer) map[int]int {
	result := map[int]int{}
	for _, a := range answers {
		result[a.status]++
	}
	return result
}

// requireAllConfirmed checks that every accepted order was confirmed and its stock reserved.
func requireAllConfirmed(t *testing.T, product int64, initial int, answers []answer) {
	t.Helper()
	awaitIdle(t, product)
	accepted := byStatus(answers)[http.StatusAccepted]
	require.Positive(t, accepted)
	result := ordersByStatus(t, product)
	total := result["CONFIRMED"]
	require.Equal(t, map[string]int{"CONFIRMED": total}, result)
	require.GreaterOrEqual(t, total, accepted, "no accepted order is lost")
	for _, a := range answers {
		if a.status == http.StatusAccepted {
			require.Equal(t, 1, count(t, orderDB, `SELECT count(*) FROM orders WHERE id = $1`, a.id))
		}
	}
	available, reserved := stock(t, product)
	require.Equal(t, [2]int{initial - total, total}, [2]int{available, reserved})
	requireConsistent(t)
}

func TestRabbitMQRestart_WhileOrdering_LosesNothing(t *testing.T) {
	product := newProduct(t, 100_000)
	stop := traffic(t, product, 10)
	time.Sleep(2 * time.Second)
	outage(t, "rabbitmq")()
	time.Sleep(10 * time.Second)
	answers := stop()
	t.Log("answers:", byStatus(answers))
	require.Equal(t, map[int]int{http.StatusAccepted: len(answers)}, byStatus(answers))
	requireAllConfirmed(t, product, 100_000, answers)
}

// requireQuickFailure checks that a request fails in a controlled way instead of hanging.
func requireQuickFailure(t *testing.T, status int, code, method, path, key string, body any) {
	t.Helper()
	start := time.Now()
	requireError(t, status, code, method, path, customers[0], key, body)
	require.Less(t, time.Since(start), 2500*time.Millisecond)
}

func TestProductDown_OrdersFailQuicklyAndLeaveNothing(t *testing.T) {
	product, key := newProduct(t, 5), uuid.NewString()
	earlier := call[order](t, http.StatusAccepted, http.MethodPost, "/api/orders", customers[0], key, items(product, 1))
	end := outage(t, "product-service")
	for range 3 {
		requireQuickFailure(t, http.StatusServiceUnavailable, "PRODUCT_SERVICE_UNAVAILABLE", http.MethodPost, "/api/orders", uuid.NewString(), items(product, 1))
	}
	again := call[order](t, http.StatusAccepted, http.MethodPost, "/api/orders", customers[0], key, items(product, 1))
	require.Equal(t, earlier.ID, again.ID, "a repeated request does not need Product")
	awaitStatus(t, earlier.ID, "CONFIRMED", soon)
	require.Equal(t, map[string]int{"CONFIRMED": 1}, ordersByStatus(t, product))
	end()
}

func TestInventoryDown_OrdersTimeOutAndReleaseTheStock(t *testing.T) {
	product := newProduct(t, 5)
	end := outage(t, "inventory-service")
	placed := place(t, product, 1)
	rejected := awaitStatus(t, placed.ID, "REJECTED", 170*time.Second)
	require.Equal(t, "TIMEOUT", *rejected.RejectReason)
	end()
	awaitIdle(t, product)
	awaitStock(t, product, 5, 0)
	requireConsistent(t)
}

func TestPostgresDown_RequestsFailQuicklyAndWaitingOrdersContinue(t *testing.T) {
	product := newProduct(t, 5)
	endInventory := outage(t, "inventory-service")
	placed := place(t, product, 1)
	endPostgres := outage(t, "postgres")
	endInventory()
	// Nginx resolves the address of a service again every 5 seconds, and answers 502 until then
	require.Eventually(t, func() bool {
		status, _, err := request(t.Context(), http.MethodGet, "/api/inventory/stocks?product_ids=1", "", "", nil)
		return err == nil && status != http.StatusBadGateway
	}, soon, 200*time.Millisecond)
	requireQuickFailure(t, http.StatusInternalServerError, "INTERNAL_ERROR", http.MethodPost, "/api/orders", uuid.NewString(), items(product, 1))
	requireQuickFailure(t, http.StatusInternalServerError, "INTERNAL_ERROR", http.MethodGet, "/api/inventory/stocks?product_ids=1", "", nil)
	time.Sleep(25 * time.Second) // longer than all retries together
	endPostgres()
	require.Eventually(t, func() bool { return orderDB.Ping(t.Context()) == nil && stockDB.Ping(t.Context()) == nil }, time.Minute, 200*time.Millisecond)
	awaitStatus(t, placed.ID, "CONFIRMED", time.Minute)
	awaitIdle(t, product)
	requireConsistent(t)
}

func TestMySQLDown_OnlyTheCatalogAndLoginFail(t *testing.T) {
	product := newProduct(t, 5)
	placed := place(t, product, 1)
	outage(t, "mysql")
	requireQuickFailure(t, http.StatusInternalServerError, "INTERNAL_ERROR", http.MethodGet, "/api/products", "", nil)
	requireQuickFailure(t, http.StatusServiceUnavailable, "PRODUCT_SERVICE_UNAVAILABLE", http.MethodPost, "/api/orders", uuid.NewString(), items(product, 1))
	awaitStatus(t, placed.ID, "CONFIRMED", soon)
}

type listed struct {
	ID    int64 `json:"id"`
	Price int   `json:"price"`
}

// listing returns the public product list, reduced to products created by this test.
func listing(t *testing.T) []listed {
	t.Helper()
	return call[[]listed](t, http.StatusOK, http.MethodGet, "/api/products?search="+t.Name(), "", "", nil)
}

func setPrice(t *testing.T, product int64, price int) {
	t.Helper()
	call[any](t, http.StatusOK, http.MethodPut, "/api/products/"+itoa(product), admin, "",
		map[string]any{"category_id": 1, "name": t.Name(), "price": price})
}

func TestProductList_IsCachedInRedisAndShowsWritesAtOnce(t *testing.T) {
	product := newProduct(t, 0)
	require.Equal(t, []listed{{product, 1000}}, listing(t))
	keys, err := compose(t.Context(), "exec", "-T", "redis", "redis-cli", "--scan", "--pattern", "*product-list:*")
	require.NoError(t, err)
	require.Contains(t, string(keys), "product-list:generation")
	for price := 2000; price < 2010; price++ {
		setPrice(t, product, price)
		require.Equal(t, []listed{{product, price}}, listing(t))
		require.Equal(t, []listed{{product, price}}, listing(t), "from the cache")
	}
}

func TestRedisDown_TheCatalogStillWorks(t *testing.T) {
	product := newProduct(t, 5)
	require.Len(t, listing(t), 1)
	end := outage(t, "redis")
	start := time.Now()
	require.Equal(t, []listed{{product, 1000}}, listing(t))
	setPrice(t, product, 2000)
	require.Equal(t, []listed{{product, 2000}}, listing(t))
	placed := place(t, product, 1)
	require.Less(t, time.Since(start), 10*time.Second)
	awaitStatus(t, placed.ID, "CONFIRMED", soon)
	end()
	require.Eventually(t, func() bool {
		_, err := compose(t.Context(), "exec", "-T", "redis", "redis-cli", "ping")
		return err == nil
	}, soon, 200*time.Millisecond)
	require.Equal(t, []listed{{product, 2000}}, listing(t), "nothing from before the outage")
}
