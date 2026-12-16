//go:build integration

package handler_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAdmin_ReadsTheOrdersOfEveryUser(t *testing.T) {
	a, pool, _ := newStack(t)
	create := func(user string) string {
		res := a.do(http.MethodPost, "/api/orders", a.token(validClaims(user)), "key-12345", validBody)
		return decode[envelope](t, res).Data.ID
	}
	first, second := create("7"), create("8")
	_, err := pool.Exec(t.Context(), `UPDATE orders SET status = 'REJECTED', reject_reason = 'TIMEOUT' WHERE id = $1`, first)
	require.NoError(t, err)
	claims := validClaims("1")
	claims["role"] = "ADMIN"
	admin := a.token(claims)

	type adminOrder struct {
		ID           string  `json:"id"`
		UserID       int64   `json:"user_id"`
		Status       string  `json:"status"`
		RejectReason *string `json:"reject_reason"`
		Items        []any   `json:"items"`
	}
	type page struct {
		Data []adminOrder   `json:"data"`
		Meta map[string]int `json:"meta"`
	}
	list := func(query string) page {
		res := a.do(http.MethodGet, "/api/admin/orders"+query, admin, "", "")
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		return decode[page](t, res)
	}
	all := list("")
	require.Equal(t, map[string]int{"page": 1, "per_page": 20, "total": 2}, all.Meta)
	require.Equal(t, []string{second, first}, []string{all.Data[0].ID, all.Data[1].ID}, "newest first")
	require.Equal(t, []int64{8, 7}, []int64{all.Data[0].UserID, all.Data[1].UserID})
	require.Len(t, all.Data[0].Items, 1)

	rejected := list("?status=REJECTED")
	require.Equal(t, 1, rejected.Meta["total"])
	require.Equal(t, first, rejected.Data[0].ID)
	require.Equal(t, "TIMEOUT", *rejected.Data[0].RejectReason)
	require.Equal(t, first, list("?per_page=1&page=2").Data[0].ID)
	require.Empty(t, list("?status=CANCELLED").Data)
	for _, query := range []string{"?status=pending", "?page=0", "?per_page=101"} {
		require.Equal(t, "VALIDATION_ERROR", errorCode(t, a.do(http.MethodGet, "/api/admin/orders"+query, admin, "", "")))
	}

	one := a.do(http.MethodGet, "/api/admin/orders/"+second, admin, "", "")
	require.Equal(t, http.StatusOK, one.Code)
	require.Equal(t, int64(8), decode[struct {
		Data adminOrder `json:"data"`
	}](t, one).Data.UserID)
	for _, id := range []string{uuid.NewString(), "abc"} {
		require.Equal(t, http.StatusNotFound, a.do(http.MethodGet, "/api/admin/orders/"+id, admin, "", "").Code)
	}
	require.Equal(t, http.StatusNotFound, a.do(http.MethodGet, "/api/orders/"+second, admin, "", "").Code,
		"the customer endpoints stay limited to own orders, also for admins")

	for _, path := range []string{"/api/admin/orders", "/api/admin/orders/" + first} {
		res := a.do(http.MethodGet, path, a.token(validClaims("7")), "", "")
		require.Equal(t, http.StatusForbidden, res.Code, "not even the owner")
		require.Equal(t, "FORBIDDEN", errorCode(t, res))
		require.Equal(t, http.StatusUnauthorized, a.do(http.MethodGet, path, "", "", "").Code)
	}
}
