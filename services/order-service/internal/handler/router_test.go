package handler_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/handler"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/model"
)

const validBody = `{"items":[{"product_id":1,"quantity":2}]}`

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

type api struct {
	t      *testing.T
	router http.Handler
	key    *rsa.PrivateKey
}

func newAPI(t *testing.T, orders handler.OrderService, ready func(context.Context) error) api {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	return api{t: t, router: handler.NewRouter(orders, &key.PublicKey, ready), key: key}
}

func validClaims(user string) jwt.MapClaims {
	return jwt.MapClaims{
		"sub": user, "iss": "auth-service", "aud": "mini-commerce", "role": "USER",
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	}
}

func (a api) token(claims jwt.MapClaims) string {
	a.t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(a.key)
	require.NoError(a.t, err)
	return token
}

func (a api) do(method, path, token, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(a.t.Context(), method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res := httptest.NewRecorder()
	a.router.ServeHTTP(res, req)
	return res
}

func errorCode(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body), res.Body.String())
	require.NotEmpty(t, body.Error.Message)
	require.NotNil(t, body.Error.Details)
	return body.Error.Code
}

type fakeOrders struct{ err error }

func (f fakeOrders) Create(context.Context, int64, string, []model.RequestedItem) (*model.Order, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &model.Order{ID: uuid.New(), Status: model.StatusPending}, nil
}

func (f fakeOrders) Get(context.Context, int64, uuid.UUID) (*model.Order, error) { return nil, f.err }

func (f fakeOrders) Cancel(context.Context, int64, uuid.UUID) (*model.Order, error) {
	return nil, f.err
}

func (f fakeOrders) List(context.Context, int64, int, int) ([]model.Order, int64, error) {
	panic("boom")
}

func (f fakeOrders) GetAny(context.Context, uuid.UUID) (*model.Order, error) { return nil, f.err }

func (f fakeOrders) ListAll(context.Context, model.OrderStatus, int, int) ([]model.Order, int64, error) {
	return nil, 0, f.err
}

func alwaysReady(context.Context) error { return nil }

func TestAuthentication(t *testing.T) {
	a := newAPI(t, fakeOrders{err: model.ErrOrderNotFound}, alwaysReady)
	other := newAPI(t, fakeOrders{}, alwaysReady)
	with := func(name string, value any) string {
		claims := validClaims("7")
		claims[name] = value
		return a.token(claims)
	}
	hmac, err := jwt.NewWithClaims(jwt.SigningMethodHS256, validClaims("7")).SignedString([]byte("secret"))
	require.NoError(t, err)
	path := "/api/orders/" + uuid.NewString()

	require.Equal(t, http.StatusNotFound, a.do(http.MethodGet, path, a.token(validClaims("7")), "", "").Code, "a valid token passes")
	for name, token := range map[string]string{
		"missing":        "",
		"garbage":        "abc",
		"other key":      other.token(validClaims("7")),
		"HMAC":           hmac,
		"expired":        with("exp", time.Now().Add(-time.Minute).Unix()),
		"no expiry":      with("exp", nil),
		"wrong audience": with("aud", "other"),
		"wrong issuer":   with("iss", "other"),
		"bad subject":    with("sub", "abc"),
	} {
		t.Run(name, func(t *testing.T) {
			res := a.do(http.MethodGet, path, token, "", "")
			require.Equal(t, http.StatusUnauthorized, res.Code)
			require.Equal(t, "UNAUTHENTICATED", errorCode(t, res))
		})
	}
}

func TestCreate_Validation(t *testing.T) {
	a := newAPI(t, fakeOrders{}, alwaysReady)
	token := a.token(validClaims("7"))
	item := `{"product_id":1,"quantity":1}`
	for name, tc := range map[string]struct{ key, body string }{
		"no key":            {"", validBody},
		"short key":         {"1234567", validBody},
		"long key":          {strings.Repeat("a", 101), validBody},
		"key with space":    {"key with space", validBody},
		"broken JSON":       {"key-12345", "{"},
		"no items":          {"key-12345", `{"items":[]}`},
		"too many items":    {"key-12345", `{"items":[` + strings.Repeat(item+",", 20) + item + `]}`},
		"quantity 0":        {"key-12345", `{"items":[{"product_id":1,"quantity":0}]}`},
		"quantity 101":      {"key-12345", `{"items":[{"product_id":1,"quantity":101}]}`},
		"quantity decimal":  {"key-12345", `{"items":[{"product_id":1,"quantity":1.5}]}`},
		"repeated product":  {"key-12345", `{"items":[` + item + "," + item + `]}`},
		"negative product":  {"key-12345", `{"items":[{"product_id":-1,"quantity":1}]}`},
		"body over maximum": {"key-12345", strings.Repeat(" ", 70_000) + validBody},
	} {
		t.Run(name, func(t *testing.T) {
			res := a.do(http.MethodPost, "/api/orders", token, tc.key, tc.body)
			require.Equal(t, http.StatusBadRequest, res.Code)
			require.Equal(t, "VALIDATION_ERROR", errorCode(t, res))
		})
	}
	require.Equal(t, http.StatusAccepted, a.do(http.MethodPost, "/api/orders", token, "key-12345", validBody).Code)
}

func TestErrorMapping(t *testing.T) {
	for code, tc := range map[string]struct {
		err    error
		status int
	}{
		"PRODUCT_NOT_FOUND":           {&model.ProductError{ProductID: 1}, http.StatusUnprocessableEntity},
		"PRODUCT_INACTIVE":            {&model.ProductError{ProductID: 1, Inactive: true}, http.StatusUnprocessableEntity},
		"IDEMPOTENCY_KEY_REUSED":      {model.ErrIdempotencyKeyReused, http.StatusUnprocessableEntity},
		"ORDER_NOT_CANCELLABLE":       {model.ErrNotCancellable, http.StatusConflict},
		"PRODUCT_SERVICE_UNAVAILABLE": {model.ErrProductServiceUnavailable, http.StatusServiceUnavailable},
		"INTERNAL_ERROR":              {errors.New("secret database detail"), http.StatusInternalServerError},
	} {
		t.Run(code, func(t *testing.T) {
			a := newAPI(t, fakeOrders{err: tc.err}, alwaysReady)
			res := a.do(http.MethodPost, "/api/orders", a.token(validClaims("7")), "key-12345", validBody)
			require.Equal(t, tc.status, res.Code)
			require.Equal(t, code, errorCode(t, res))
			require.NotContains(t, res.Body.String(), "secret")
		})
	}
}

func TestPanicAndUnknownRoute(t *testing.T) {
	a := newAPI(t, fakeOrders{}, alwaysReady)
	res := a.do(http.MethodGet, "/api/orders", a.token(validClaims("7")), "", "")
	require.Equal(t, http.StatusInternalServerError, res.Code)
	require.Equal(t, "INTERNAL_ERROR", errorCode(t, res))
	require.Equal(t, "NOT_FOUND", errorCode(t, a.do(http.MethodGet, "/nope", "", "", "")))
}

func TestCorrelationIDAndHealth(t *testing.T) {
	a := newAPI(t, fakeOrders{}, func(context.Context) error { return errors.New("down") })
	for sent, kept := range map[string]bool{"abc-1": true, "bad id": false, strings.Repeat("a", 65): false, "": false} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", http.NoBody)
		req.Header.Set("X-Correlation-ID", sent)
		res := httptest.NewRecorder()
		a.router.ServeHTTP(res, req)
		require.Equal(t, http.StatusOK, res.Code)
		require.Equal(t, kept, res.Header().Get("X-Correlation-ID") == sent)
		require.NotEmpty(t, res.Header().Get("X-Correlation-ID"))
	}
	require.Equal(t, http.StatusServiceUnavailable, a.do(http.MethodGet, "/ready", "", "", "").Code)
}
