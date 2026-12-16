//go:build load

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const k6Image = "grafana/k6:2.4.0"

type summary struct {
	Accepted   int     `json:"accepted"`
	Overloaded int     `json:"overloaded"` // 503: allowed, and creates no order
	Unexpected int     `json:"unexpected"`
	Average    int     `json:"avg_ms"`
	P95        int     `json:"p95_ms"`
	Max        int     `json:"max_ms"`
	Seconds    float64 `json:"seconds"`
}

// network returns the network of the stack under test, which depends on the Compose project name.
func network(t *testing.T) string {
	t.Helper()
	out, err := compose(t.Context(), "config", "--format", "json")
	require.NoError(t, err)
	var config struct {
		Networks map[string]struct {
			Name string `json:"name"`
		} `json:"networks"`
	}
	require.NoError(t, json.Unmarshal(out, &config))
	require.NotEmpty(t, config.Networks["default"].Name)
	return config.Networks["default"].Name
}

// load runs tests/load/orders.js in the network of the stack. settings look like "VUS=100".
func load(t *testing.T, product int64, settings ...string) summary {
	t.Helper()
	dir, err := filepath.Abs(root + "/tests/load")
	require.NoError(t, err)
	tokens, err := json.Marshal(customers)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(dir+"/tokens.json", tokens, 0o600))
	me := fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()) // tokens.json is readable by its owner only

	args := []string{"run", "--rm", "--network", network(t), "--user", me, "-v", dir + ":/load:ro"}
	for _, s := range append(settings, "BASE_URL=http://gateway", "PRODUCT_ID="+itoa(product), "RUN_ID="+uuid.NewString()) {
		args = append(args, "-e", s)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	out, err := run(ctx, "docker", append(args, k6Image, "run", "--quiet", "/load/orders.js")...)
	require.NoError(t, err)
	var s summary
	require.NoError(t, json.Unmarshal(out, &s), "%s", out)
	t.Logf("k6: %+v", s)
	return s
}

// requireOneWinner checks the table in docs/roadmap.md 5.1.
func requireOneWinner(t *testing.T, product int64, s summary) {
	t.Helper()
	start := time.Now()
	awaitIdle(t, product)
	t.Logf("idle %.1fs after the last request", time.Since(start).Seconds())
	result := ordersByStatus(t, product)
	total := result["CONFIRMED"] + result["REJECTED INSUFFICIENT_STOCK"]
	require.Equal(t, map[string]int{"CONFIRMED": 1, "REJECTED INSUFFICIENT_STOCK": total - 1}, result)
	require.GreaterOrEqual(t, total, s.Accepted)
	available, reserved := stock(t, product)
	require.Equal(t, [2]int{0, 1}, [2]int{available, reserved}, "available, reserved")
	require.Equal(t, 1, count(t, stockDB, `SELECT count(*) FROM inventory_reservations WHERE product_id = $1 AND status = 'RESERVED'`, product))
	requireConsistent(t)
}

func TestLoad_LastItem(t *testing.T) {
	product := newProduct(t, 1)
	s := load(t, product)
	require.Zero(t, s.Unexpected)
	requireOneWinner(t, product, s)
}

func TestLoad_TenKeys_TenOrders(t *testing.T) {
	product := newProduct(t, 1000)
	s := load(t, product, "DISTINCT_KEYS=10")
	require.Zero(t, s.Unexpected)
	awaitIdle(t, product)
	require.Equal(t, map[string]int{"CONFIRMED": 10}, ordersByStatus(t, product))
	awaitStock(t, product, 990, 10)
}

func TestLoad_TenUnits_OrdersOfOneToThree(t *testing.T) {
	product := newProduct(t, 10)
	load(t, product, "MAX_QUANTITY=3")
	awaitIdle(t, product)
	available, reserved := stock(t, product)
	require.Equal(t, 10, available+reserved)
	require.Zero(t, available, "some order of 1 unit always takes the last one")
	require.Equal(t, reserved, count(t, orderDB, `
SELECT COALESCE(sum(i.quantity), 0) FROM orders o JOIN order_items i ON i.order_id = o.id
WHERE i.product_id = $1 AND o.status = 'CONFIRMED'`, product))
	requireConsistent(t)
}

// restartDuring restarts a service once the first orders have arrived.
func restartDuring(t *testing.T, product int64, service string) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for t.Context().Err() == nil {
			var n int
			if err := orderDB.QueryRow(t.Context(), `SELECT count(*) FROM order_items WHERE product_id = $1`, product).Scan(&n); err == nil && n > 100 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if _, err := compose(t.Context(), "restart", "--no-deps", service); err != nil {
			t.Error(err)
		}
	}()
	return done
}

func TestLoad_RestartsDuringTheRun_SameResult(t *testing.T) {
	for _, service := range []string{"inventory-service", "rabbitmq"} {
		t.Run(service, func(t *testing.T) {
			product := newProduct(t, 1)
			restarted := restartDuring(t, product, service)
			s := load(t, product, "VUS=200", "ITERATIONS=3000")
			<-restarted
			_, err := compose(t.Context(), "up", "-d", "--no-recreate", "--wait")
			require.NoError(t, err)
			require.Zero(t, s.Unexpected+s.Overloaded, "Order does not depend on %s", service)
			requireOneWinner(t, product, s)
		})
	}
}

func scale(t *testing.T, inventory, orders int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	_, err := compose(ctx, "up", "-d", "--no-recreate", "--wait",
		"--scale", fmt.Sprintf("inventory-service=%d", inventory), "--scale", fmt.Sprintf("order-service=%d", orders))
	require.NoError(t, err)
	awaitGateway()
}

func TestLoad_Scaled_SameResult(t *testing.T) {
	scale(t, 3, 2)
	t.Cleanup(func() { scale(t, 1, 1) })
	product := newProduct(t, 1)
	s := load(t, product)
	require.Zero(t, s.Unexpected)
	requireOneWinner(t, product, s)
}

func TestLoad_DeployDuringTraffic_LosesNothing(t *testing.T) {
	product := newProduct(t, 100_000)
	stop := traffic(t, product, 20)
	time.Sleep(2 * time.Second)
	for _, service := range []string{"order-service", "inventory-service"} {
		_, err := compose(t.Context(), "up", "-d", "--no-deps", "--force-recreate", "--wait", service)
		require.NoError(t, err)
		time.Sleep(8 * time.Second)
	}
	end := time.Now()
	answers := stop()
	t.Log("answers (0 = connection lost):", byStatus(answers))
	var first, last time.Time
	for _, a := range answers {
		if a.status != http.StatusAccepted {
			if first.IsZero() || a.at.Before(first) {
				first = a.at
			}
			if a.at.After(last) {
				last = a.at
			}
		}
	}
	t.Logf("the failed requests were sent within %.1fs", last.Sub(first).Seconds())
	require.Less(t, last.Sub(first), 15*time.Second)
	require.Greater(t, end.Sub(last), 5*time.Second, "no lasting errors")
	requireAllConfirmed(t, product, 100_000, answers)
}
