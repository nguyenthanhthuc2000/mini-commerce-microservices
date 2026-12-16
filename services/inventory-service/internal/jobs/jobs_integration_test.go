//go:build integration

package jobs_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/jobs"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/repository"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/testdb"
)

func TestCleanup_DeletesOnlyOldFinishedEvents(t *testing.T) {
	pool := testdb.New(t)
	_, err := pool.Exec(t.Context(), `
INSERT INTO outbox_events (id, aggregate_id, routing_key, payload, created_at, published_at)
SELECT gen_random_uuid(), gen_random_uuid(), kind, '{}', now() - interval '30 days', published
FROM (VALUES ('old', now() - interval '8 days', 2500), ('recent', now() - interval '6 days', 3), ('unpublished', NULL, 4)) AS v(kind, published, n),
     generate_series(1, n)`)
	require.NoError(t, err)
	_, err = pool.Exec(t.Context(), `
INSERT INTO processed_events (event_id, event_type, processed_at)
SELECT gen_random_uuid(), 'x', now() - age FROM (VALUES (interval '8 days', 1200), (interval '6 days', 2)) AS v(age, n), generate_series(1, n)`)
	require.NoError(t, err)

	require.NoError(t, jobs.Cleanup(pool, repository.New())(t.Context()))
	require.Zero(t, testdb.Count(t, pool, `SELECT count(*) FROM outbox_events WHERE routing_key = 'old'`))
	require.Equal(t, 3, testdb.Count(t, pool, `SELECT count(*) FROM outbox_events WHERE routing_key = 'recent'`))
	require.Equal(t, 4, testdb.Count(t, pool, `SELECT count(*) FROM outbox_events WHERE routing_key = 'unpublished'`))
	require.Equal(t, 2, testdb.Count(t, pool, `SELECT count(*) FROM processed_events`))
}
