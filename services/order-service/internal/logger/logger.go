// Package logger carries the correlation id in the context and adds it to every log line.
package logger

import (
	"context"
	"log/slog"
)

type correlationKey struct{}

// WithCorrelationID returns a context that carries the id.
func WithCorrelationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, correlationKey{}, id)
}

// CorrelationID returns the id in the context, or an empty string.
func CorrelationID(ctx context.Context) string {
	id, _ := ctx.Value(correlationKey{}).(string)
	return id
}

// From returns a logger that includes the correlation id.
func From(ctx context.Context) *slog.Logger {
	return slog.Default().With("correlation_id", CorrelationID(ctx))
}
