package integration_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGateway_ServesTheAPIDocsOfEveryService(t *testing.T) {
	status, page, err := request(t.Context(), http.MethodGet, "/docs/", "", "", nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.Contains(t, string(page), "swagger-ui")

	for _, service := range []string{"auth-service", "product-service", "order-service", "inventory-service"} {
		status, spec, err := request(t.Context(), http.MethodGet, "/docs/specs/"+service+".yaml", "", "", nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status, service)
		require.True(t, strings.HasPrefix(string(spec), "openapi: 3.1.0"), service)
	}

	// The docs have their own port, where "Try it out" reaches the API
	docs := "http://localhost:" + port("API_DOCS_PORT", "8090")
	for path, want := range map[string]int{
		"/": http.StatusOK, "/docs/specs/order-service.yaml": http.StatusOK,
		"/api/products": http.StatusOK, "/api/orders": http.StatusUnauthorized, "/internal/products?ids=1": http.StatusNotFound,
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, docs+path, http.NoBody)
		require.NoError(t, err)
		res, err := client.Do(req)
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())
		require.Equal(t, want, res.StatusCode, path)
	}

	// Documenting /internal does not expose it
	status, _, err = request(t.Context(), http.MethodGet, "/internal/products?ids=1", "", "", nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, status)
}
