//go:build integration

// Package testdb gives each integration test its own migrated PostgreSQL database.
package testdb

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/migrations"
)

// The container is shared by the tests of a package and removed by testcontainers afterwards.
var server = sync.OnceValues(func() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	container, err := postgres.Run(ctx, "postgres:16-alpine", postgres.BasicWaitStrategies())
	if err != nil {
		return "", fmt.Errorf("start postgres: %w", err)
	}
	return container.ConnectionString(ctx, "sslmode=disable")
})

// DSN creates an empty database and returns its DSN.
func DSN(t *testing.T) string {
	t.Helper()
	admin, err := server()
	require.NoError(t, err)
	pool, err := pgxpool.New(t.Context(), admin)
	require.NoError(t, err)
	defer pool.Close()
	name := "t" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = pool.Exec(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	return strings.Replace(admin, "/postgres?", "/"+name+"?", 1)
}

// New returns a pool on a fresh, migrated database.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := DSN(t)
	require.NoError(t, migrations.Up(dsn))
	pool, err := pgxpool.New(t.Context(), dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

// Count runs a query that returns one number.
func Count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(t.Context(), sql, args...).Scan(&n))
	return n
}
