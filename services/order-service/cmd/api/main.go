// Command api runs the Order Service.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/config"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/handler"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/middleware"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/product"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/repository"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/service"
)

// Must stay below stop_grace_period in docker-compose.yml.
const shutdownTimeout = 20 * time.Second

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "order-service"))
	if err := run(); err != nil {
		slog.Error("service stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	key, err := middleware.LoadPublicKey(cfg.JWTPublicKeyPath)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseDSN)
	if err != nil {
		return errors.New("ORDER_DB_DSN is not a valid DSN") // the original error may quote the password
	}
	poolConfig.MaxConns = cfg.DatabaseMaxConns
	poolConfig.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()

	gin.SetMode(gin.ReleaseMode)
	orders := service.NewOrders(pool, repository.New(), product.NewClient(cfg.ProductURL))
	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.HTTPPort),
		Handler:           handler.NewRouter(orders, key, pool.Ping),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       90 * time.Second, // longer than the gateway's keepalive
	}

	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	slog.Info("listening", "port", cfg.HTTPPort)

	select {
	case err := <-failed:
		return fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut down HTTP: %w", err)
	}
	return nil
}
