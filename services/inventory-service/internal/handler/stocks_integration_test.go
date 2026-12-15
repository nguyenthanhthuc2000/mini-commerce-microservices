//go:build integration

package handler_test

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/handler"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/repository"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/service"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/testdb"
)

func TestStockAPI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	pool := testdb.New(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	router := handler.NewRouter(service.NewStocks(pool, repository.New()), &key.PublicKey, pool.Ping)
	token := func(role string) string {
		signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"sub": "42", "iss": "auth-service", "aud": "mini-commerce", "role": role, "exp": time.Now().Add(time.Hour).Unix(),
		}).SignedString(key)
		require.NoError(t, err)
		return "Bearer " + signed
	}
	do := func(method, path, auth, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/inventory/stocks"+path, strings.NewReader(body))
		req.Header.Set("Authorization", auth)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res
	}
	admin := token("ADMIN")
	adjust := func(body string) *httptest.ResponseRecorder {
		return do(http.MethodPost, "/101/adjustments", admin, body)
	}
	history := `SELECT count(*) FROM stock_adjustments`

	// Only admins may write
	for auth, status := range map[string]int{"": http.StatusUnauthorized, "Bearer x": http.StatusUnauthorized, token("USER"): http.StatusForbidden} {
		require.Equal(t, status, do(http.MethodPost, "/101/adjustments", auth, `{"delta":1,"reason":"x"}`).Code)
	}

	// Below zero on a product without a stock row: nothing is left behind
	res := adjust(`{"delta":-1,"reason":"x"}`)
	require.Equal(t, http.StatusConflict, res.Code)
	require.Contains(t, res.Body.String(), "STOCK_WOULD_BE_NEGATIVE")
	require.Zero(t, testdb.Count(t, pool, `SELECT count(*) FROM stocks`))

	res = adjust(`{"delta":50,"reason":"Initial stock intake"}`)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.JSONEq(t, `{"data":{"product_id":101,"available_quantity":50,"reserved_quantity":0}}`, res.Body.String())
	require.JSONEq(t, `{"data":{"product_id":101,"available_quantity":45,"reserved_quantity":0}}`, adjust(`{"delta":-5,"reason":"Damaged"}`).Body.String())
	require.Equal(t, http.StatusConflict, adjust(`{"delta":-46,"reason":"Too many"}`).Code)
	require.Equal(t, 2, testdb.Count(t, pool, history))
	require.Equal(t, 1, testdb.Count(t, pool, history+` WHERE delta = -5 AND reason = 'Damaged' AND created_by = 42`))

	for _, body := range []string{"{", `{"delta":0,"reason":"x"}`, `{"delta":1}`, `{"delta":1,"reason":"  "}`, `{"delta":1.5,"reason":"x"}`, `{"delta":1000001,"reason":"x"}`, `{"delta":1,"reason":"` + strings.Repeat("a", 256) + `"}`} {
		require.Equal(t, http.StatusBadRequest, adjust(body).Code, body)
	}
	require.Equal(t, http.StatusBadRequest, do(http.MethodPost, "/0/adjustments", admin, `{"delta":1,"reason":"x"}`).Code)

	// Reading is public; a product without stock shows 0
	res = do(http.MethodGet, "?product_ids=102,101,101", "", "")
	require.Equal(t, http.StatusOK, res.Code)
	require.JSONEq(t, `{"data":[{"product_id":102,"available_quantity":0},{"product_id":101,"available_quantity":45}]}`, res.Body.String())
	for _, query := range []string{"", "?product_ids=", "?product_ids=a", "?product_ids=-1", "?product_ids=" + strings.Repeat("1,", 50) + "1"} {
		require.Equal(t, http.StatusBadRequest, do(http.MethodGet, query, "", "").Code, query)
	}
}
