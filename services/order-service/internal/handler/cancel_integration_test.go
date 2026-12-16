//go:build integration

package handler_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/testdb"
)

func TestCancel(t *testing.T) {
	a, pool, _ := newStack(t)
	token := a.token(validClaims("7"))
	create := func(key string) string {
		return decode[envelope](t, a.do(http.MethodPost, "/api/orders", token, key, validBody)).Data.ID
	}
	events := func(id string) int {
		return testdb.Count(t, pool, `SELECT count(*) FROM outbox_events WHERE aggregate_id = $1 AND routing_key = 'order.cancelled'`, id)
	}

	for _, status := range []string{"PENDING", "CONFIRMED"} {
		id := create("key-" + status)
		_, err := pool.Exec(t.Context(), `UPDATE orders SET status = $2 WHERE id = $1`, id, status)
		require.NoError(t, err)
		require.Equal(t, http.StatusNotFound, a.do(http.MethodPost, "/api/orders/"+id+"/cancel", a.token(validClaims("8")), "", "").Code)
		require.Zero(t, events(id), "another user changes nothing")
		for range 2 {
			res := a.do(http.MethodPost, "/api/orders/"+id+"/cancel", token, "", "")
			require.Equal(t, http.StatusOK, res.Code, res.Body.String())
			require.Equal(t, "CANCELLED", decode[envelope](t, res).Data.Status)
		}
		require.Equal(t, 1, events(id), "one event for two requests")
		var payload []byte
		require.NoError(t, pool.QueryRow(t.Context(), `SELECT payload->'data' FROM outbox_events WHERE aggregate_id = $1 AND routing_key = 'order.cancelled'`, id).Scan(&payload))
		var data map[string]string
		require.NoError(t, json.Unmarshal(payload, &data))
		require.Equal(t, map[string]string{"order_id": id, "reason": "USER_CANCELLED"}, data)
	}

	rejected := create("key-rejected")
	_, err := pool.Exec(t.Context(), `UPDATE orders SET status = 'REJECTED', reject_reason = 'TIMEOUT' WHERE id = $1`, rejected)
	require.NoError(t, err)
	res := a.do(http.MethodPost, "/api/orders/"+rejected+"/cancel", token, "", "")
	require.Equal(t, http.StatusConflict, res.Code)
	require.Equal(t, "ORDER_NOT_CANCELLABLE", errorCode(t, res))
	require.Equal(t, http.StatusNotFound, a.do(http.MethodPost, "/api/orders/"+uuid.NewString()+"/cancel", token, "", "").Code)
	require.Equal(t, http.StatusNotFound, a.do(http.MethodPost, "/api/orders/abc/cancel", token, "", "").Code)
}

func TestCancel_FailureMidway_KeepsTheOrder(t *testing.T) {
	a, pool, _ := newStack(t)
	token := a.token(validClaims("7"))
	id := decode[envelope](t, a.do(http.MethodPost, "/api/orders", token, "key-12345", validBody)).Data.ID
	_, err := pool.Exec(t.Context(), `ALTER TABLE outbox_events RENAME TO outbox_broken`)
	require.NoError(t, err)
	require.Equal(t, http.StatusInternalServerError, a.do(http.MethodPost, "/api/orders/"+id+"/cancel", token, "", "").Code)
	require.Equal(t, 1, testdb.Count(t, pool, `SELECT count(*) FROM orders WHERE status = 'PENDING'`))
}
