package product

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/logger"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/model"
)

const twoProducts = `{"data":[{"id":1,"name":"A","price":1000,"status":"ACTIVE"},{"id":2,"name":"B","price":5,"status":"INACTIVE"}]}`

func serve(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return NewClient(server.URL)
}

func TestGetProducts_ReturnsKnownProducts(t *testing.T) {
	client := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/products" || r.URL.Query().Get("ids") != "1,2,3" || r.Header.Get("X-Correlation-ID") != "trace-1" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(twoProducts))
	})
	products, err := client.GetProducts(logger.WithCorrelationID(t.Context(), "trace-1"), []int64{1, 2, 3})
	require.NoError(t, err)
	require.Equal(t, map[int64]model.Product{
		1: {ID: 1, Name: "A", Price: 1000, Active: true},
		2: {ID: 2, Name: "B", Price: 5},
	}, products)
}

func TestGetProducts_SlowService_FailsWithinBudgetWithoutRetry(t *testing.T) {
	var calls atomic.Int32
	client := serve(t, func(_ http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		select {
		case <-time.After(5 * time.Second):
		case <-r.Context().Done():
		}
	})
	start := time.Now()
	_, err := client.GetProducts(t.Context(), []int64{1})
	require.ErrorIs(t, err, model.ErrProductServiceUnavailable)
	require.Less(t, time.Since(start), 2500*time.Millisecond)
	require.Equal(t, int32(1), calls.Load())
}

func TestGetProducts_RetriesOnceAfter503(t *testing.T) {
	var calls atomic.Int32
	client := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(twoProducts))
	})
	_, err := client.GetProducts(t.Context(), []int64{1})
	require.NoError(t, err)
	require.Equal(t, int32(2), calls.Load())
}

func TestGetProducts_Failures(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
		calls  int32
	}{
		"keeps failing with 503": {http.StatusServiceUnavailable, "", 2},
		"500 is not retried":     {http.StatusInternalServerError, "", 1},
		"invalid JSON":           {http.StatusOK, "{", 1},
		"negative price":         {http.StatusOK, `{"data":[{"id":1,"name":"A","price":-1,"status":"ACTIVE"}]}`, 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			client := serve(t, func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			_, err := client.GetProducts(t.Context(), []int64{1})
			require.ErrorIs(t, err, model.ErrProductServiceUnavailable)
			require.Equal(t, tc.calls, calls.Load())
		})
	}
}

func TestGetProducts_ConnectionRefused(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	_, err := NewClient(server.URL).GetProducts(t.Context(), []int64{1})
	require.ErrorIs(t, err, model.ErrProductServiceUnavailable)
}

func TestGetProducts_LimitsConcurrency(t *testing.T) {
	release := make(chan struct{})
	client := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		<-release
		_, _ = w.Write([]byte(twoProducts))
	})
	client.slots = make(chan struct{}, 1)
	client.budget = 300 * time.Millisecond

	var wg sync.WaitGroup
	wg.Go(func() { _, _ = client.GetProducts(t.Context(), []int64{1}) })
	require.Eventually(t, func() bool { return len(client.slots) == 1 }, time.Second, time.Millisecond)
	_, err := client.GetProducts(t.Context(), []int64{1})
	require.ErrorIs(t, err, model.ErrProductServiceUnavailable)
	close(release)
	wg.Wait()
}
