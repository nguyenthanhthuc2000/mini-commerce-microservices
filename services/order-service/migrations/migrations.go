// Package migrations embeds the SQL migrations and runs them.
package migrations

import (
	"embed"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // registers the pgx5:// driver
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed *.sql
var files embed.FS

// Up applies every pending migration.
func Up(dsn string) error { return run(dsn, (*migrate.Migrate).Up) }

// Down reverts every migration.
func Down(dsn string) error { return run(dsn, (*migrate.Migrate).Down) }

func run(dsn string, step func(*migrate.Migrate) error) (err error) {
	source, err := iofs.New(files, ".")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	_, address, found := strings.Cut(dsn, "://")
	if !found {
		return errors.New("the database DSN must be a postgres:// URL")
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, "pgx5://"+address)
	if err != nil {
		return fmt.Errorf("open migrations: %w", err)
	}
	defer func() {
		sourceErr, dbErr := m.Close()
		err = errors.Join(err, sourceErr, dbErr)
	}()
	if err := step(m); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("run migrations: %w", err)
	}
	return nil
}
