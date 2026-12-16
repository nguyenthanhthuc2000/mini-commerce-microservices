// Package jobs runs periodic work.
//
// This package is the same in Order and Inventory: change both together.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/messaging"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/repository"
)

const (
	runTimeout   = 25 * time.Second
	cleanupBatch = 1000
)

// Every returns a worker that runs the job at once and then at the interval. A failure is logged;
// the next run tries again.
func Every(interval time.Duration, name string, job func(context.Context) error) func(context.Context) {
	return func(ctx context.Context) {
		for {
			runCtx, cancel := context.WithTimeout(ctx, runTimeout)
			err := job(runCtx)
			cancel()
			if err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "job failed", "job", name, "error", err)
			}
			if !messaging.Sleep(ctx, interval) {
				return
			}
		}
	}
}

// Cleaner deletes old events.
type Cleaner interface {
	DeleteOldEvents(ctx context.Context, db repository.DBTX, limit int) (int, error)
}

// Cleanup returns a job that deletes old events in batches, to keep each statement short.
func Cleanup(db repository.DBTX, repo Cleaner) func(context.Context) error {
	return func(ctx context.Context) error {
		for {
			n, err := repo.DeleteOldEvents(ctx, db, cleanupBatch)
			if err != nil || n < cleanupBatch {
				return err
			}
		}
	}
}
