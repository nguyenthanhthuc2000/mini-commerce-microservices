// Command migrate applies (up) or reverts (down) the database migrations.
package main

import (
	"log/slog"
	"os"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/migrations"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	direction := "up"
	if len(os.Args) > 1 {
		direction = os.Args[1]
	}
	dsn := os.Getenv("INVENTORY_DB_DSN")
	if dsn == "" {
		slog.Error("INVENTORY_DB_DSN is required")
		os.Exit(1)
	}

	var err error
	switch direction {
	case "up":
		err = migrations.Up(dsn)
	case "down":
		err = migrations.Down(dsn)
	default:
		slog.Error("usage: migrate [up|down]")
		os.Exit(2)
	}
	if err != nil {
		slog.Error("migration failed", "direction", direction, "error", err)
		os.Exit(1)
	}
	slog.Info("migrations done", "direction", direction)
}
