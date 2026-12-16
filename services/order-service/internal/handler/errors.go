package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/logger"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/model"
)

type errorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details"`
}

func respondError(c *gin.Context, status int, code, message string, details map[string]any) {
	if details == nil {
		details = map[string]any{}
	}
	c.JSON(status, gin.H{"error": errorBody{Code: code, Message: message, Details: details}})
}

func respondInvalid(c *gin.Context, details map[string]any) {
	respondError(c, http.StatusBadRequest, "VALIDATION_ERROR", "The request is invalid", details)
}

func respondInternal(c *gin.Context) {
	respondError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Unexpected error", nil)
}

func respondUnauthenticated(c *gin.Context) {
	respondError(c, http.StatusUnauthorized, "UNAUTHENTICATED", "A valid access token is required", nil)
}

func respondForbidden(c *gin.Context) {
	respondError(c, http.StatusForbidden, "FORBIDDEN", "You are not allowed to do this", nil)
}

func respondNotFound(c *gin.Context) {
	respondError(c, http.StatusNotFound, "NOT_FOUND", "Resource not found", nil)
}

// respondFailure is the only place that maps domain errors to HTTP. See docs/api-contracts.md §1.5.
func respondFailure(c *gin.Context, err error) {
	var product *model.ProductError
	switch {
	case errors.As(err, &product):
		code, message := "PRODUCT_NOT_FOUND", "A product in the order does not exist"
		if product.Inactive {
			code, message = "PRODUCT_INACTIVE", "A product in the order is no longer sold"
		}
		respondError(c, http.StatusUnprocessableEntity, code, message, map[string]any{"product_id": product.ProductID})
	case errors.Is(err, model.ErrIdempotencyKeyReused):
		respondError(c, http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED",
			"This Idempotency-Key was already used with a different request", nil)
	case errors.Is(err, model.ErrOrderNotFound):
		respondNotFound(c)
	case errors.Is(err, model.ErrNotCancellable):
		respondError(c, http.StatusConflict, "ORDER_NOT_CANCELLABLE", "This order can no longer be cancelled", nil)
	case errors.Is(err, model.ErrProductServiceUnavailable):
		respondError(c, http.StatusServiceUnavailable, "PRODUCT_SERVICE_UNAVAILABLE",
			"Products cannot be checked right now, please try again", nil)
	default:
		logger.From(c.Request.Context()).Error("request failed", "error", err)
		respondInternal(c)
	}
}
