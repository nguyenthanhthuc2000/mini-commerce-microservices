package handler

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/middleware"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/model"
)

const (
	maxProductIDs = 50
	maxDelta      = 1_000_000
	maxReason     = 255
	maxBodyBytes  = 16 << 10
)

// StockService is what the HTTP layer needs from the business layer.
type StockService interface {
	Levels(ctx context.Context, productIDs []int64) (map[int64]int, error)
	Adjust(ctx context.Context, a model.Adjustment) (model.StockLevel, error)
}

type stockHandler struct{ stocks StockService }

type availability struct {
	ProductID int64 `json:"product_id"`
	Available int   `json:"available_quantity"`
}

type stockResponse struct {
	availability
	Reserved int `json:"reserved_quantity"`
}

type adjustRequest struct {
	Delta  int    `json:"delta"`
	Reason string `json:"reason"`
}

func (h stockHandler) list(c *gin.Context) {
	ids, ok := parseIDs(c.Query("product_ids"))
	if !ok {
		respondInvalid(c, map[string]any{"product_ids": "must be 1 to 50 comma-separated product ids"})
		return
	}
	levels, err := h.stocks.Levels(c.Request.Context(), ids)
	if err != nil {
		respondFailure(c, err)
		return
	}
	data := make([]availability, len(ids))
	for i, id := range ids {
		data[i] = availability{ProductID: id, Available: levels[id]} // 0 without a stock row
	}
	c.JSON(http.StatusOK, gin.H{"data": data})
}

func parseIDs(value string) ([]int64, bool) {
	parts := strings.Split(value, ",")
	if len(parts) > maxProductIDs {
		return nil, false
	}
	ids := make([]int64, 0, len(parts))
	for _, part := range parts {
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id <= 0 {
			return nil, false
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, true
}

func (h stockHandler) adjust(c *gin.Context) {
	productID, err := strconv.ParseInt(c.Param("productId"), 10, 64)
	if err != nil || productID <= 0 {
		respondInvalid(c, map[string]any{"productId": "must be a positive integer"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var body adjustRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		respondInvalid(c, map[string]any{"body": "must be valid JSON matching the documented format"})
		return
	}
	problems := map[string]any{}
	if body.Delta == 0 || body.Delta > maxDelta || body.Delta < -maxDelta {
		problems["delta"] = "must be a non-zero integer between -1000000 and 1000000"
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxReason || strings.ContainsRune(reason, 0) {
		problems["reason"] = "must be 1 to 255 characters"
	}
	if len(problems) > 0 {
		respondInvalid(c, problems)
		return
	}
	level, err := h.stocks.Adjust(c.Request.Context(), model.Adjustment{
		ProductID: productID, Delta: body.Delta, Reason: reason, CreatedBy: middleware.CurrentUser(c).ID,
	})
	if err != nil {
		respondFailure(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": stockResponse{
		availability: availability{ProductID: level.ProductID, Available: level.Available}, Reserved: level.Reserved,
	}})
}
