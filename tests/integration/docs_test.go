package integration_test

import (
	"io"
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

	// Each service alone, on its own port
	for service, address := range map[string]string{
		"auth-service": port("AUTH_DOCS_PORT", "8091"), "product-service": port("PRODUCT_DOCS_PORT", "8092"),
		"order-service": port("ORDER_DOCS_PORT", "8093"), "inventory-service": port("INVENTORY_DOCS_PORT", "8094"),
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
			"http://localhost:"+address+"/docs/swagger-initializer.js", http.NoBody)
		require.NoError(t, err)
		res, err := client.Do(req)
		require.NoError(t, err)
		script, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())
		require.Contains(t, string(script), `url: "specs/`+service+`.yaml"`)
	}

	// Documenting /internal does not expose it
	status, _, err = request(t.Context(), http.MethodGet, "/internal/products?ids=1", "", "", nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, status)
}
