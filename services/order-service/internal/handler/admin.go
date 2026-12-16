package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/model"
)

// adminOrderResponse also tells whose order it is.
type adminOrderResponse struct {
	orderResponse
	UserID int64 `json:"user_id"`
}

func toAdminResponse(o *model.Order) adminOrderResponse {
	return adminOrderResponse{orderResponse: toResponse(o), UserID: o.UserID}
}

func (h orderHandler) adminList(c *gin.Context) {
	page, perPage, ok := pagination(c)
	if !ok {
		return
	}
	status := model.OrderStatus(c.Query("status"))
	if status != "" && !status.Valid() {
		respondInvalid(c, map[string]any{"status": "must be PENDING, CONFIRMED, REJECTED or CANCELLED"})
		return
	}
	orders, total, err := h.orders.ListAll(c.Request.Context(), status, page, perPage)
	if err != nil {
		respondFailure(c, err)
		return
	}
	data := make([]adminOrderResponse, len(orders))
	for i := range orders {
		data[i] = toAdminResponse(&orders[i])
	}
	c.JSON(http.StatusOK, gin.H{"data": data, "meta": gin.H{"page": page, "per_page": perPage, "total": total}})
}

func (h orderHandler) adminGet(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondNotFound(c)
		return
	}
	order, err := h.orders.GetAny(c.Request.Context(), id)
	if err != nil {
		respondFailure(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": toAdminResponse(order)})
}
