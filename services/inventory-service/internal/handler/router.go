// Package handler exposes the service over HTTP.
package handler

import (
	"context"
	"crypto/rsa"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/logger"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/middleware"
)

const (
	requestTimeout = 8 * time.Second // shorter than the gateway's 10s
	readyTimeout   = time.Second
)

// NewRouter builds the HTTP routes. ready reports whether the dependencies are reachable.
func NewRouter(stocks StockService, key *rsa.PublicKey, ready func(context.Context) error) *gin.Engine {
	r := gin.New()
	r.HandleMethodNotAllowed = false
	r.Use(middleware.CorrelationID())
	r.NoRoute(respondNotFound)

	r.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	r.GET("/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), readyTimeout)
		defer cancel()
		if err := ready(ctx); err != nil {
			logger.From(ctx).Warn("not ready", "error", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	h := stockHandler{stocks: stocks}
	api := r.Group("/api/inventory/stocks", middleware.RequestLog(), middleware.Recovery(respondInternal),
		middleware.Timeout(requestTimeout))
	api.GET("", h.list)
	api.POST("/:productId/adjustments", middleware.Authenticate(key, respondUnauthenticated),
		middleware.RequireRole(middleware.RoleAdmin, respondForbidden), h.adjust)
	return r
}
