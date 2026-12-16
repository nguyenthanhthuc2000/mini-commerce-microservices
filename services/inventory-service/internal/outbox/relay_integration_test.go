//go:build integration

package outbox_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/outbox"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/repository"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/testdb"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/testmq"
)

const target = "order.inventory-events"

func insert(t *testing.T, pool *pgxpool.Pool, eventType string, n int) {
	t.Helper()
	for range n {
		event, err := messaging.NewEnvelope(eventType, "corr-1", map[string]string{})
		require.NoError(t, err)
		require.NoError(t, repository.New().InsertOutbox(t.Context(), pool, uuid.New(), &event))
	}
}

func unpublished(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	return testdb.Count(t, pool, `SELECT count(*) FROM outbox_events WHERE published_at IS NULL`)
}

func TestRelay_UnroutableEventsDoNotBlockAValidOne(t *testing.T) {
	broker, pool := testmq.New(t), testdb.New(t)
	ch := broker.Channel(t)
	insert(t, pool, "nobody.listens", 50)
	insert(t, pool, messaging.EventInventoryReserved, 1)
	testmq.Start(t, outbox.NewRelay(pool, repository.New(), broker.Connect(t)).Run)

	require.Eventually(t, func() bool { return testmq.Depth(t, ch, target) == 1 }, 10*time.Second, 20*time.Millisecond)
	require.Eventually(t, func() bool { return unpublished(t, pool) == 50 }, 5*time.Second, 20*time.Millisecond)
	require.Equal(t, 50, testdb.Count(t, pool, `
SELECT count(*) FROM outbox_events
WHERE attempts = 1 AND last_error LIKE 'unroutable%' AND next_attempt_at > now() + interval '1 second'`))

	d, ok, err := ch.Get(target, true)
	require.NoError(t, err)
	require.True(t, ok)
	event, err := messaging.ParseEnvelope(d.Body)
	require.NoError(t, err)
	require.Equal(t, event.EventID.String(), d.MessageId)
	require.Equal(t, messaging.EventInventoryReserved, d.Type)
	require.EqualValues(t, 2, d.DeliveryMode, "persistent")
	require.Equal(t, "corr-1", d.Headers["correlation_id"])
}

func TestMarkFailed_DoublesTheDelayUpTo60Seconds(t *testing.T) {
	pool := testdb.New(t)
	insert(t, pool, "nobody.listens", 1)
	var id uuid.UUID
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT id FROM outbox_events`).Scan(&id))
	for _, want := range []float64{5, 10, 20, 40, 60, 60} {
		require.NoError(t, repository.New().MarkFailed(t.Context(), pool, id, "x"))
		var delay float64
		require.NoError(t, pool.QueryRow(t.Context(),
			`SELECT extract(epoch FROM next_attempt_at - clock_timestamp())::float8 FROM outbox_events`).Scan(&delay))
		require.InDelta(t, want, delay, 1)
	}
}

func TestRelay_TwoRelays_PublishEachEventOnce(t *testing.T) {
	broker, pool := testmq.New(t), testdb.New(t)
	ch := broker.Channel(t)
	insert(t, pool, messaging.EventInventoryReserved, 300)
	for range 2 {
		testmq.Start(t, outbox.NewRelay(pool, repository.New(), broker.Connect(t)).Run)
	}
	require.Eventually(t, func() bool { return unpublished(t, pool) == 0 }, 15*time.Second, 20*time.Millisecond)
	require.Equal(t, 300, testmq.Depth(t, ch, target))
	seen := map[string]bool{}
	for i := range 300 {
		d, ok, err := ch.Get(target, true)
		require.NoError(t, err)
		require.True(t, ok, strconv.Itoa(i))
		seen[d.MessageId] = true
	}
	require.Len(t, seen, 300)
}

func TestRelay_BrokerDown_LeavesEventsUntouchedAndCatchesUp(t *testing.T) {
	broker, pool := testmq.New(t), testdb.New(t)
	conn := broker.Connect(t)
	testmq.Start(t, outbox.NewRelay(pool, repository.New(), conn).Run)
	broker.Ctl(t, "stop_app")
	require.Eventually(t, func() bool { return !conn.Ready() }, 10*time.Second, 10*time.Millisecond)
	insert(t, pool, messaging.EventInventoryReserved, 3)
	require.Never(t, func() bool {
		return testdb.Count(t, pool, `SELECT count(*) FROM outbox_events WHERE attempts > 0 OR published_at IS NOT NULL`) > 0
	}, 2*time.Second, 200*time.Millisecond)
	broker.Ctl(t, "start_app")
	require.Eventually(t, func() bool { return unpublished(t, pool) == 0 }, 40*time.Second, 50*time.Millisecond)
	require.Equal(t, 3, testmq.Depth(t, broker.Channel(t), target))
}
