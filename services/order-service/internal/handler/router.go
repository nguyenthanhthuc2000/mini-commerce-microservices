// Package handler exposes the service over HTTP.
package handler

import (
	"context"
	"crypto/rsa"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/logger"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/middleware"
)

const (
	requestTimeout = 8 * time.Second // shorter than the gateway's 10s
	readyTimeout   = time.Second
)

// NewRouter builds the HTTP routes. ready reports whether the dependencies are reachable.
func NewRouter(orders OrderService, key *rsa.PublicKey, ready func(context.Context) error) *gin.Engine {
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

	h := orderHandler{orders: orders}
	authenticated := r.Group("", middleware.RequestLog(), middleware.Recovery(respondInternal),
		middleware.Timeout(requestTimeout), middleware.Authenticate(key, respondUnauthenticated))
	api := authenticated.Group("/api/orders")
	api.POST("", h.create)
	api.GET("", h.list)
	api.GET("/:id", h.get)
	api.POST("/:id/cancel", h.cancel)

	admin := authenticated.Group("/api/admin/orders", middleware.RequireRole(middleware.RoleAdmin, respondForbidden))
	admin.GET("", h.adminList)
	admin.GET("/:id", h.adminGet)
	return r
}
