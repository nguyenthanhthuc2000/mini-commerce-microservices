// Package integration_test tests the running Compose stack from the outside: HTTP through the
// gateway, SQL to check the result, and RabbitMQ to deliver events by hand.
// Run it with make test-integration. Every test creates its own product, so nothing needs cleaning.
package integration_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/require"
)

const root = "../.."

var (
	env       map[string]string
	base      string
	admin     string   // access token
	customers []string // access tokens of the demo users
	orderDB   *pgxpool.Pool
	stockDB   *pgxpool.Pool
	client    = &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 100}}
)

func TestMain(m *testing.M) {
	if err := connect(); err != nil {
		fmt.Fprintln(os.Stderr, "The stack must be running and seeded (make up seed):", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func connect() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var err error
	if env, err = readEnv(root + "/.env"); err != nil {
		return err
	}
	base = "http://localhost:" + port("GATEWAY_PORT", "80")
	if orderDB, err = openDB(ctx, "order"); err != nil {
		return err
	}
	if stockDB, err = openDB(ctx, "inventory"); err != nil {
		return err
	}
	// Not through the API: logins are rate-limited
	out, err := compose(ctx, "exec", "-T", "auth-service", "php", "artisan", "load-test:tokens")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, &customers); err != nil {
		return fmt.Errorf("read tokens: %w", err)
	}
	var session struct {
		Data struct {
			Token string `json:"access_token"`
		} `json:"data"`
	}
	body, err := login(ctx)
	if err != nil {
		return fmt.Errorf("log in as admin: %w", err)
	}
	if err := json.Unmarshal(body, &session); err != nil {
		return err
	}
	admin = session.Data.Token
	return nil
}

// login waits when the rate limit is reached, which happens when the suite is started repeatedly.
func login(ctx context.Context) ([]byte, error) {
	for {
		status, body, err := request(ctx, http.MethodPost, "/api/auth/login", "", "",
			map[string]string{"email": "admin@example.com", "password": "password123"})
		if err != nil {
			return nil, err
		}
		if status == http.StatusOK {
			return body, nil
		}
		if status != http.StatusTooManyRequests {
			return nil, fmt.Errorf("status %d: %s", status, body)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
}

func readEnv(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		name, value, found := strings.Cut(scanner.Text(), "=")
		if found && !strings.HasPrefix(name, "#") {
			values[name] = value
		}
	}
	return values, scanner.Err()
}

func port(name, fallback string) string {
	if env[name] != "" {
		return env[name]
	}
	return fallback
}

func openDB(ctx context.Context, name string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, fmt.Sprintf("postgres://%s_user:%s@127.0.0.1:%s/%s_db?sslmode=disable",
		name, env[strings.ToUpper(name)+"_DB_PASSWORD"], port("POSTGRES_PORT", "5432"), name))
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("connect to %s_db: %w", name, err)
	}
	return pool, nil
}

// compose runs docker compose on the stack.
func compose(ctx context.Context, args ...string) ([]byte, error) {
	return run(ctx, "docker", append([]string{"compose"}, args...)...)
}

func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, stderr.String())
	}
	return out, nil
}

// containers changes the state of one service only; "docker compose start" would also start what
// the service depends on.
func containers(t *testing.T, action, service string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	ids, err := compose(ctx, "ps", "-aq", service)
	require.NoError(t, err)
	_, err = run(ctx, "docker", append([]string{action}, strings.Fields(string(ids))...)...)
	require.NoError(t, err)
}

// awaitGateway waits until every Nginx worker has resolved the service names again, which happens
// every 5 seconds. A restarted container can have a new address, and its old one another service.
func awaitGateway() { time.Sleep(6 * time.Second) }

// outage stops a service. It starts again with the returned function, or after the test.
func outage(t *testing.T, service string) (end func()) {
	t.Helper()
	containers(t, "stop", service)
	ended := false
	end = func() {
		if !ended {
			ended = true
			containers(t, "start", service)
		}
	}
	t.Cleanup(func() {
		end()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_, err := compose(ctx, "up", "-d", "--no-recreate", "--wait")
		require.NoError(t, err, "the stack must be healthy for the next test")
		awaitGateway()
	})
	return end
}

func request(ctx context.Context, method, path, token, key string, body any) (int, []byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(res.Body)
	return res.StatusCode, answer, err
}

type order struct {
	ID           uuid.UUID `json:"id"`
	Status       string    `json:"status"`
	RejectReason *string   `json:"reject_reason"`
}

type item struct {
	ProductID int64 `json:"product_id"`
	Quantity  int   `json:"quantity"`
}

// call fails the test unless the answer has the status; it returns the data.
func call[T any](t *testing.T, want int, method, path, token, key string, body any) T {
	t.Helper()
	status, answer, err := request(t.Context(), method, path, token, key, body)
	require.NoError(t, err)
	require.Equal(t, want, status, "%s", answer)
	var envelope struct {
		Data T `json:"data"`
	}
	require.NoError(t, json.Unmarshal(answer, &envelope))
	return envelope.Data
}

func requireError(t *testing.T, status int, code, method, path, token, key string, body any) {
	t.Helper()
	got, answer, err := request(t.Context(), method, path, token, key, body)
	require.NoError(t, err)
	require.Equal(t, status, got, "%s", answer)
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(answer, &envelope), "%s", answer)
	require.Equal(t, code, envelope.Error.Code)
}

// newProduct creates a product with stock and takes it off sale after the test.
func newProduct(t *testing.T, stock int) int64 {
	t.Helper()
	created := call[struct {
		ID int64 `json:"id"`
	}](t, http.StatusCreated, http.MethodPost, "/api/products", admin, "",
		map[string]any{"category_id": 1, "sku": "TEST-" + uuid.NewString(), "name": t.Name(), "price": 1000})
	t.Cleanup(func() {
		_, _, _ = request(context.Background(), http.MethodDelete, fmt.Sprintf("/api/products/%d", created.ID), admin, "", nil)
	})
	if stock > 0 {
		call[any](t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/inventory/stocks/%d/adjustments", created.ID), admin, "",
			map[string]any{"delta": stock, "reason": t.Name()})
	}
	return created.ID
}

func items(product int64, quantity int) map[string][]item {
	return map[string][]item{"items": {{ProductID: product, Quantity: quantity}}}
}

func place(t *testing.T, product int64, quantity int) order {
	t.Helper()
	return call[order](t, http.StatusAccepted, http.MethodPost, "/api/orders", customers[0], uuid.NewString(), items(product, quantity))
}

func cancel(t *testing.T, id uuid.UUID) order {
	t.Helper()
	return call[order](t, http.StatusOK, http.MethodPost, "/api/orders/"+id.String()+"/cancel", customers[0], "", nil)
}

func awaitStatus(t *testing.T, id uuid.UUID, status string, limit time.Duration) order {
	t.Helper()
	var last order
	require.Eventually(t, func() bool {
		last = call[order](t, http.StatusOK, http.MethodGet, "/api/orders/"+id.String(), customers[0], "", nil)
		return last.Status == status
	}, limit, 100*time.Millisecond, "order %s should become %s", id, status)
	return last
}

func stock(t *testing.T, product int64) (available, reserved int) {
	t.Helper()
	require.NoError(t, stockDB.QueryRow(t.Context(),
		`SELECT available_quantity, reserved_quantity FROM stocks WHERE product_id = $1`, product).Scan(&available, &reserved))
	return available, reserved
}

func awaitStock(t *testing.T, product int64, available, reserved int) {
	t.Helper()
	require.Eventually(t, func() bool {
		a, r := stock(t, product)
		return a == available && r == reserved
	}, 30*time.Second, 100*time.Millisecond, "product %d should have %d available and %d reserved", product, available, reserved)
}

func count(t *testing.T, db *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, db.QueryRow(t.Context(), sql, args...).Scan(&n))
	return n
}

// ordersByStatus counts the orders for a product, for example {"CONFIRMED": 1}.
func ordersByStatus(t *testing.T, product int64) map[string]int {
	t.Helper()
	rows, err := orderDB.Query(t.Context(), `
SELECT concat_ws(' ', o.status, o.reject_reason), count(*)
FROM orders o JOIN order_items i ON i.order_id = o.id WHERE i.product_id = $1 GROUP BY 1`, product)
	require.NoError(t, err)
	result := map[string]int{}
	var status string
	var n int
	_, err = pgx.ForEachRow(rows, []any{&status, &n}, func() error { result[status] = n; return nil })
	require.NoError(t, err)
	return result
}

func openChannel(t *testing.T) *amqp.Channel {
	t.Helper()
	conn, err := amqp.Dial(fmt.Sprintf("amqp://%s:%s@127.0.0.1:%s/", env["RABBITMQ_USER"], env["RABBITMQ_PASSWORD"], port("RABBITMQ_PORT", "5672")))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	ch, err := conn.Channel()
	require.NoError(t, err)
	return ch
}

func depth(t *testing.T, ch *amqp.Channel, queue string) int {
	t.Helper()
	q, err := ch.QueueDeclarePassive(queue, true, false, false, false, nil)
	require.NoError(t, err)
	return q.Messages
}

// requireConsistent checks what must hold for the whole system once it is idle.
func requireConsistent(t *testing.T) {
	t.Helper()
	require.Zero(t, count(t, stockDB, `SELECT count(*) FROM (
SELECT s.product_id FROM stocks s
LEFT JOIN inventory_reservations r ON r.product_id = s.product_id AND r.status = 'RESERVED'
GROUP BY s.product_id, s.reserved_quantity
HAVING s.reserved_quantity <> COALESCE(SUM(r.quantity), 0)) x`), "reserved = sum of reservations")
	require.Zero(t, count(t, stockDB, `SELECT count(*) FROM (
SELECT s.product_id FROM stocks s
LEFT JOIN stock_adjustments a ON a.product_id = s.product_id
GROUP BY s.product_id, s.available_quantity, s.reserved_quantity
HAVING s.available_quantity + s.reserved_quantity <> COALESCE(SUM(a.delta), 0)) x`), "available + reserved = sum of adjustments")
	ch := openChannel(t)
	for _, queue := range []string{"inventory.order-events.dlq", "order.inventory-events.dlq"} {
		require.Zero(t, depth(t, ch, queue), queue)
	}
}

// awaitIdle waits until every order for the product is settled and no event is under way.
func awaitIdle(t *testing.T, product int64) {
	t.Helper()
	ch := openChannel(t)
	idle := func() bool {
		waiting := count(t, orderDB, `SELECT count(*) FROM orders o JOIN order_items i ON i.order_id = o.id WHERE i.product_id = $1 AND o.status = 'PENDING'`, product)
		for _, db := range []*pgxpool.Pool{orderDB, stockDB} {
			waiting += count(t, db, `SELECT count(*) FROM outbox_events WHERE published_at IS NULL`)
		}
		for _, queue := range []string{"inventory.order-events", "order.inventory-events"} {
			waiting += depth(t, ch, queue) + depth(t, ch, queue+".retry")
		}
		return waiting == 0
	}
	deadline := time.Now().Add(2 * time.Minute)
	// Twice, because an event in a consumer's hands is in none of these places for a moment
	for quiet := 0; quiet < 2; {
		require.True(t, time.Now().Before(deadline), "the system did not become idle")
		if idle() {
			quiet++
			time.Sleep(2 * time.Second)
		} else {
			quiet = 0
			time.Sleep(200 * time.Millisecond)
		}
	}
}
