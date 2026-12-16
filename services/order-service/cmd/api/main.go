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
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/consumer"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/handler"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/jobs"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/middleware"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/outbox"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/product"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/repository"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/service"
)

const (
	shutdownTimeout = 20 * time.Second // must stay below stop_grace_period in docker-compose.yml
	expireEvery     = 30 * time.Second
	cleanupEvery    = time.Hour
)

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
	repo := repository.New()
	orders := service.NewOrders(pool, repo, product.NewClient(cfg.ProductURL))
	conn := messaging.NewConnection(cfg.RabbitMQURL)
	events := messaging.NewConsumer(conn, consumer.New(orders), pool.Ping)
	ready := func(ctx context.Context) error {
		if err := pool.Ping(ctx); err != nil {
			return err
		}
		if !conn.Ready() {
			return messaging.ErrNotConnected
		}
		if !events.Ready() {
			return errors.New("consumer is not subscribed")
		}
		return nil
	}
	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.HTTPPort),
		Handler:           handler.NewRouter(orders, key, ready),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       90 * time.Second, // longer than the gateway's keepalive
	}

	serveFailed := make(chan error, 1)
	go func() { serveFailed <- server.ListenAndServe() }()
	stopConnection := start(ctx, conn.Run)
	stopRelay := start(ctx, outbox.NewRelay(pool, repo, conn).Run)
	stopConsumer := start(ctx, events.Run)
	stopExpiry := start(ctx, jobs.Every(expireEvery, "expire pending orders", orders.ExpirePending))
	stopCleanup := start(ctx, jobs.Every(cleanupEvery, "delete old events", jobs.Cleanup(pool, repo)))
	slog.Info("listening", "port", cfg.HTTPPort)

	var cause error
	select {
	case err := <-serveFailed:
		cause = fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	limit, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	// New work stops first; the relay then still publishes, and the connection goes last
	return errors.Join(cause, server.Shutdown(limit), stopConsumer(limit), stopExpiry(limit), stopCleanup(limit),
		stopRelay(limit), stopConnection(limit))
}

// start runs a worker in the background. The returned function stops it and waits for its work in
// progress. Workers do not stop with ctx themselves, because their order matters.
func start(ctx context.Context, run func(context.Context)) func(limit context.Context) error {
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	go func() {
		defer close(done)
		run(ctx)
	}()
	return func(limit context.Context) error {
		cancel()
		select {
		case <-done:
			return nil
		case <-limit.Done():
			return errors.New("a worker did not stop in time")
		}
	}
}
