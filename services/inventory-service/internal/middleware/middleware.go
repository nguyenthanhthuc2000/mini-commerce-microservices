// Package middleware holds the Gin middleware of the service.
package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/logger"
)

const correlationHeader = "X-Correlation-ID"

// Same format as the gateway: the value is logged and stored in VARCHAR(64).
var validCorrelationID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// CorrelationID puts the request's id in the context, replacing a missing or invalid one.
func CorrelationID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(correlationHeader)
		if !validCorrelationID.MatchString(id) {
			id = uuid.NewString()
		}
		c.Header(correlationHeader, id)
		c.Request = c.Request.WithContext(logger.WithCorrelationID(c.Request.Context(), id))
		c.Next()
	}
}

// Timeout bounds everything a request does.
func Timeout(d time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), d)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// RequestLog writes one line per request.
func RequestLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		level := slog.LevelInfo
		if c.Writer.Status() >= http.StatusInternalServerError {
			level = slog.LevelError
		}
		ctx := c.Request.Context()
		logger.From(ctx).Log(ctx, level, "request",
			"method", c.Request.Method, "route", c.FullPath(), "status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds())
	}
}

// Recovery logs a panic and lets the caller write the response.
func Recovery(respond func(*gin.Context)) gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, cause any) {
		logger.From(c.Request.Context()).Error("panic recovered", "cause", cause)
		respond(c)
		c.Abort()
	})
}
