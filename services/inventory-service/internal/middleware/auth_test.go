package middleware_test

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/middleware"
)

func TestAuthenticateAndRequireRole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	router := gin.New()
	status := func(code int) func(*gin.Context) { return func(c *gin.Context) { c.Status(code) } }
	router.GET("/", middleware.Authenticate(&key.PublicKey, status(http.StatusUnauthorized)),
		middleware.RequireRole(middleware.RoleAdmin, status(http.StatusForbidden)), status(http.StatusOK))

	valid := func() jwt.MapClaims {
		return jwt.MapClaims{"sub": "1", "iss": "auth-service", "aud": "mini-commerce", "role": "ADMIN", "exp": time.Now().Add(time.Hour).Unix()}
	}
	for name, tc := range map[string]struct {
		claim string
		value any
		key   *rsa.PrivateKey
		want  int
	}{
		"admin":          {"role", "ADMIN", key, http.StatusOK},
		"user":           {"role", "USER", key, http.StatusForbidden},
		"no role":        {"role", nil, key, http.StatusForbidden},
		"other key":      {"role", "ADMIN", other, http.StatusUnauthorized},
		"expired":        {"exp", time.Now().Add(-time.Minute).Unix(), key, http.StatusUnauthorized},
		"no expiry":      {"exp", nil, key, http.StatusUnauthorized},
		"wrong audience": {"aud", "other", key, http.StatusUnauthorized},
		"wrong issuer":   {"iss", "other", key, http.StatusUnauthorized},
		"bad subject":    {"sub", "x", key, http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			claims := valid()
			claims[tc.claim] = tc.value
			token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(tc.key)
			require.NoError(t, err)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
			req.Header.Set("Authorization", "Bearer "+token)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			require.Equal(t, tc.want, res.Code)
		})
	}
}
