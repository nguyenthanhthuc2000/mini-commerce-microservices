//go:build integration

package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/product"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/repository"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/service"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/testdb"
)

// fakeCatalog follows docs/api-contracts.md §4: product 1 and 2 are sold, 3 is inactive.
type fakeCatalog struct {
	calls atomic.Int32
	down  atomic.Bool
}

func (f *fakeCatalog) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.calls.Add(1)
	if f.down.Load() {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	known := map[string]string{
		"1": `{"id":1,"name":"iPhone 16","price":20000000,"status":"ACTIVE"}`,
		"2": `{"id":2,"name":"AirPods 4","price":5000000,"status":"ACTIVE"}`,
		"3": `{"id":3,"name":"Old phone","price":1,"status":"INACTIVE"}`,
	}
	var found []string
	for id := range strings.SplitSeq(r.URL.Query().Get("ids"), ",") {
		if p, ok := known[id]; ok {
			found = append(found, p)
		}
	}
	_, _ = w.Write([]byte(`{"data":[` + strings.Join(found, ",") + `]}`))
}

type order struct {
	ID          string `json:"id"`
	OrderCode   string `json:"order_code"`
	Status      string `json:"status"`
	TotalAmount int64  `json:"total_amount"`
	CreatedAt   string `json:"created_at"`
	Items       []struct {
		ProductID   int64  `json:"product_id"`
		ProductName string `json:"product_name"`
		UnitPrice   int64  `json:"unit_price"`
		Quantity    int    `json:"quantity"`
		Subtotal    int64  `json:"subtotal"`
	} `json:"items"`
}

func decode[T any](t *testing.T, res *httptest.ResponseRecorder) T {
	t.Helper()
	var body T
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body), res.Body.String())
	return body
}

type envelope struct {
	Data order `json:"data"`
}

func newStack(t *testing.T) (api, *pgxpool.Pool, *fakeCatalog) {
	t.Helper()
	pool := testdb.New(t)
	catalog := &fakeCatalog{}
	server := httptest.NewServer(catalog)
	t.Cleanup(server.Close)
	orders := service.NewOrders(pool, repository.New(), product.NewClient(server.URL))
	return newAPI(t, orders, pool.Ping), pool, catalog
}

func TestCreate_StoresOrderAndEventWithServerPrices(t *testing.T) {
	a, pool, _ := newStack(t)
	token := a.token(validClaims("7"))
	// The client tries to set its own price
	res := a.do(http.MethodPost, "/api/orders", token, "key-12345",
		`{"items":[{"product_id":2,"quantity":1,"unit_price":1},{"product_id":1,"quantity":2,"price":1}]}`)
	require.Equal(t, http.StatusAccepted, res.Code, res.Body.String())
	created := decode[envelope](t, res).Data
	require.Equal(t, "/api/orders/"+created.ID, res.Header().Get("Location"))
	require.Equal(t, "PENDING", created.Status)
	require.Equal(t, int64(45_000_000), created.TotalAmount)
	require.Regexp(t, `^ORD-\d{8}-\d{6}$`, created.OrderCode)
	require.Contains(t, res.Body.String(), `"reject_reason":null`)

	got := a.do(http.MethodGet, "/api/orders/"+created.ID, token, "", "")
	require.Equal(t, http.StatusOK, got.Code)
	require.JSONEq(t, res.Body.String(), got.Body.String())

	var id, aggregate, key, correlation string
	var payload []byte
	require.NoError(t, pool.QueryRow(t.Context(),
		`SELECT id, aggregate_id, routing_key, correlation_id, payload FROM outbox_events WHERE published_at IS NULL`).
		Scan(&id, &aggregate, &key, &correlation, &payload))
	require.Equal(t, created.ID, aggregate)
	require.Equal(t, "order.created", key)
	require.Equal(t, res.Header().Get("X-Correlation-ID"), correlation)
	var event map[string]any
	require.NoError(t, json.Unmarshal(payload, &event))
	require.Equal(t, id, event["event_id"])
	require.Equal(t, "order.created", event["event_type"])
	require.InDelta(t, 1, event["version"], 0)
	require.Equal(t, "order-service", event["producer"])
	require.Equal(t, correlation, event["correlation_id"])
	require.Equal(t, map[string]any{
		"order_id": created.ID, "user_id": float64(7),
		"items": []any{
			map[string]any{"product_id": float64(1), "quantity": float64(2)},
			map[string]any{"product_id": float64(2), "quantity": float64(1)},
		},
	}, event["data"])
}

func TestCreate_FailureMidway_LeavesNothing(t *testing.T) {
	a, pool, _ := newStack(t)
	_, err := pool.Exec(t.Context(), `ALTER TABLE outbox_events RENAME TO outbox_broken`)
	require.NoError(t, err)
	res := a.do(http.MethodPost, "/api/orders", a.token(validClaims("7")), "key-12345", validBody)
	require.Equal(t, http.StatusInternalServerError, res.Code)
	require.Equal(t, 0, testdb.Count(t, pool, `SELECT (SELECT count(*) FROM orders) + (SELECT count(*) FROM order_items)`))
}

func TestCreate_UnavailableProducts_CreateNothing(t *testing.T) {
	a, pool, catalog := newStack(t)
	token := a.token(validClaims("7"))
	post := func(id string) *httptest.ResponseRecorder {
		return a.do(http.MethodPost, "/api/orders", token, "key-"+id+"-xxxx", `{"items":[{"product_id":`+id+`,"quantity":1}]}`)
	}
	require.Equal(t, "PRODUCT_INACTIVE", errorCode(t, post("3")))
	require.Equal(t, "PRODUCT_NOT_FOUND", errorCode(t, post("99")))
	catalog.down.Store(true)
	res := post("1")
	require.Equal(t, http.StatusServiceUnavailable, res.Code)
	require.Equal(t, "PRODUCT_SERVICE_UNAVAILABLE", errorCode(t, res))
	require.Equal(t, 0, testdb.Count(t, pool, `SELECT count(*) FROM orders`))
}

func TestCreate_Replay(t *testing.T) {
	a, pool, catalog := newStack(t)
	token := a.token(validClaims("7"))
	first := a.do(http.MethodPost, "/api/orders", token, "key-12345", `{"items":[{"product_id":1,"quantity":1},{"product_id":2,"quantity":1}]}`)
	require.Equal(t, http.StatusAccepted, first.Code)

	catalog.down.Store(true) // a replay must not need Product
	again := a.do(http.MethodPost, "/api/orders", token, "key-12345", `{"items":[{"product_id":2,"quantity":1},{"product_id":1,"quantity":1}]}`)
	require.Equal(t, http.StatusAccepted, again.Code, "item order does not matter")
	require.JSONEq(t, first.Body.String(), again.Body.String())
	require.Equal(t, int32(1), catalog.calls.Load())

	other := a.do(http.MethodPost, "/api/orders", token, "key-12345", validBody)
	require.Equal(t, http.StatusUnprocessableEntity, other.Code)
	require.Equal(t, "IDEMPOTENCY_KEY_REUSED", errorCode(t, other))

	catalog.down.Store(false)
	require.Equal(t, http.StatusAccepted, a.do(http.MethodPost, "/api/orders", a.token(validClaims("8")), "key-12345", validBody).Code,
		"keys are scoped to the user")
	require.Equal(t, 2, testdb.Count(t, pool, `SELECT count(*) FROM orders`))
	require.Equal(t, 2, testdb.Count(t, pool, `SELECT count(*) FROM outbox_events`))
}

func TestCreate_ConcurrentSameKey_CreatesOneOrder(t *testing.T) {
	const requests = 50
	a, pool, _ := newStack(t)
	token := a.token(validClaims("7"))
	start := make(chan struct{})
	results := make([]*httptest.ResponseRecorder, requests)
	var wg sync.WaitGroup
	for i := range requests {
		// Two different bodies compete for the key: losers with the other body must get 422
		body := `{"items":[{"product_id":1,"quantity":` + strconv.Itoa(1+i%2) + `}]}`
		wg.Go(func() {
			<-start
			results[i] = a.do(http.MethodPost, "/api/orders", token, "key-12345", body)
		})
	}
	close(start)
	wg.Wait()

	ids := map[string]bool{}
	accepted, refused := map[int]int{}, map[int]int{}
	for i, res := range results {
		switch res.Code {
		case http.StatusAccepted:
			ids[decode[envelope](t, res).Data.ID] = true
			accepted[i%2]++
		case http.StatusUnprocessableEntity:
			refused[i%2]++
		default:
			t.Errorf("unexpected status %d: %s", res.Code, res.Body)
		}
	}
	require.Len(t, ids, 1)
	require.Len(t, accepted, 1, "only the winning body is accepted")
	require.Len(t, refused, 1)
	require.Equal(t, 1, testdb.Count(t, pool, `SELECT count(*) FROM orders`))
	require.Equal(t, 1, testdb.Count(t, pool, `SELECT count(*) FROM order_items`))
	require.Equal(t, 1, testdb.Count(t, pool, `SELECT count(*) FROM outbox_events`))
}

func TestRead_OnlyOwnOrders(t *testing.T) {
	a, _, _ := newStack(t)
	mine, theirs := a.token(validClaims("7")), a.token(validClaims("8"))
	var ids []string
	for i := range 3 {
		res := a.do(http.MethodPost, "/api/orders", mine, "key-number-"+strconv.Itoa(i), validBody)
		ids = append(ids, decode[envelope](t, res).Data.ID)
	}
	other := a.do(http.MethodGet, "/api/orders/"+ids[0], theirs, "", "")
	require.Equal(t, http.StatusNotFound, other.Code)
	require.Equal(t, "NOT_FOUND", errorCode(t, other))
	require.Equal(t, http.StatusNotFound, a.do(http.MethodGet, "/api/orders/not-a-uuid", mine, "", "").Code)

	type page struct {
		Data []order        `json:"data"`
		Meta map[string]int `json:"meta"`
	}
	first := decode[page](t, a.do(http.MethodGet, "/api/orders?per_page=2", mine, "", ""))
	require.Equal(t, map[string]int{"page": 1, "per_page": 2, "total": 3}, first.Meta)
	require.Equal(t, []string{ids[2], ids[1]}, []string{first.Data[0].ID, first.Data[1].ID}, "newest first")
	require.Len(t, first.Data[0].Items, 1)
	require.Len(t, decode[page](t, a.do(http.MethodGet, "/api/orders?per_page=2&page=2", mine, "", "")).Data, 1)
	require.JSONEq(t, `{"data":[],"meta":{"page":1,"per_page":20,"total":0}}`, a.do(http.MethodGet, "/api/orders", theirs, "", "").Body.String())
	for _, query := range []string{"page=0", "per_page=101", "page=x"} {
		require.Equal(t, http.StatusBadRequest, a.do(http.MethodGet, "/api/orders?"+query, mine, "", "").Code)
	}
}
