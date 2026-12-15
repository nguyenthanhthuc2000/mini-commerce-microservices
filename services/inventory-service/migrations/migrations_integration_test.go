//go:build integration

package migrations_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/testdb"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/migrations"
)

func TestMigrations_UpDownUp(t *testing.T) {
	dsn := testdb.DSN(t)
	pool, err := pgxpool.New(t.Context(), dsn)
	require.NoError(t, err)
	defer pool.Close()
	tables := `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name <> 'schema_migrations'`

	require.NoError(t, migrations.Up(dsn))
	require.Equal(t, 6, testdb.Count(t, pool, tables))
	require.NoError(t, migrations.Down(dsn))
	require.Equal(t, 0, testdb.Count(t, pool, tables))
	require.NoError(t, migrations.Up(dsn))
	require.NoError(t, migrations.Up(dsn), "running again changes nothing")
	require.Equal(t, 6, testdb.Count(t, pool, tables))
}
