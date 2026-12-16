package handler

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/middleware"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/model"
)

const (
	maxItems       = 20
	maxQuantity    = 100
	minKeyLength   = 8
	maxKeyLength   = 100
	maxBodyBytes   = 64 << 10
	defaultPerPage = 20
	maxPerPage     = 100
	maxPage        = 1_000_000
)

// OrderService is what the HTTP layer needs from the business layer.
type OrderService interface {
	Create(ctx context.Context, userID int64, key string, items []model.RequestedItem) (*model.Order, error)
	Get(ctx context.Context, userID int64, id uuid.UUID) (*model.Order, error)
	Cancel(ctx context.Context, userID int64, id uuid.UUID) (*model.Order, error)
	List(ctx context.Context, userID int64, page, perPage int) ([]model.Order, int64, error)
	// For admins: the orders of every user. An empty status means all of them.
	GetAny(ctx context.Context, id uuid.UUID) (*model.Order, error)
	ListAll(ctx context.Context, status model.OrderStatus, page, perPage int) ([]model.Order, int64, error)
}

type orderHandler struct{ orders OrderService }

type createRequest struct {
	Items []struct {
		ProductID int64 `json:"product_id"`
		Quantity  int   `json:"quantity"`
	} `json:"items"`
}

type itemResponse struct {
	ProductID   int64  `json:"product_id"`
	ProductName string `json:"product_name"`
	UnitPrice   int64  `json:"unit_price"`
	Quantity    int    `json:"quantity"`
	Subtotal    int64  `json:"subtotal"`
}

type orderResponse struct {
	ID           uuid.UUID      `json:"id"`
	OrderCode    string         `json:"order_code"`
	Status       string         `json:"status"`
	RejectReason *string        `json:"reject_reason"`
	TotalAmount  int64          `json:"total_amount"`
	Items        []itemResponse `json:"items"`
	CreatedAt    time.Time      `json:"created_at"`
}

func toResponse(o *model.Order) orderResponse {
	items := make([]itemResponse, len(o.Items))
	for i, item := range o.Items {
		items[i] = itemResponse(item)
	}
	return orderResponse{
		ID: o.ID, OrderCode: o.Code, Status: string(o.Status), RejectReason: o.RejectReason,
		TotalAmount: o.TotalAmount, Items: items, CreatedAt: o.CreatedAt.UTC(),
	}
}

func (h orderHandler) create(c *gin.Context) {
	key := c.GetHeader("Idempotency-Key")
	if !validKey(key) {
		respondInvalid(c, map[string]any{"Idempotency-Key": "must be 8 to 100 printable ASCII characters"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var body createRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		respondInvalid(c, map[string]any{"body": "must be valid JSON matching the documented format"})
		return
	}
	items, problems := validate(body)
	if len(problems) > 0 {
		respondInvalid(c, problems)
		return
	}
	order, err := h.orders.Create(c.Request.Context(), middleware.CurrentUser(c).ID, key, items)
	if err != nil {
		respondFailure(c, err)
		return
	}
	c.Header("Location", "/api/orders/"+order.ID.String())
	c.JSON(http.StatusAccepted, gin.H{"data": toResponse(order)})
}

func validKey(key string) bool {
	if len(key) < minKeyLength || len(key) > maxKeyLength {
		return false
	}
	for _, r := range key {
		if r < '!' || r > '~' {
			return false
		}
	}
	return true
}

func validate(body createRequest) ([]model.RequestedItem, map[string]any) {
	problems := map[string]any{}
	if len(body.Items) == 0 || len(body.Items) > maxItems {
		problems["items"] = fmt.Sprintf("must contain 1 to %d items", maxItems)
		return nil, problems
	}
	items := make([]model.RequestedItem, 0, len(body.Items))
	seen := make(map[int64]bool, len(body.Items))
	for i, item := range body.Items {
		field := "items." + strconv.Itoa(i)
		if item.ProductID <= 0 {
			problems[field+".product_id"] = "must be a positive integer"
		} else if seen[item.ProductID] {
			problems[field+".product_id"] = "must not be repeated"
		}
		if item.Quantity < 1 || item.Quantity > maxQuantity {
			problems[field+".quantity"] = fmt.Sprintf("must be between 1 and %d", maxQuantity)
		}
		seen[item.ProductID] = true
		items = append(items, model.RequestedItem{ProductID: item.ProductID, Quantity: item.Quantity})
	}
	return items, problems
}

func (h orderHandler) get(c *gin.Context) { respondOrder(c, h.orders.Get) }

func (h orderHandler) cancel(c *gin.Context) { respondOrder(c, h.orders.Cancel) }

func respondOrder(c *gin.Context, use func(context.Context, int64, uuid.UUID) (*model.Order, error)) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		respondNotFound(c)
		return
	}
	order, err := use(c.Request.Context(), middleware.CurrentUser(c).ID, id)
	if err != nil {
		respondFailure(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": toResponse(order)})
}

func (h orderHandler) list(c *gin.Context) {
	page, perPage, ok := pagination(c)
	if !ok {
		return
	}
	orders, total, err := h.orders.List(c.Request.Context(), middleware.CurrentUser(c).ID, page, perPage)
	if err != nil {
		respondFailure(c, err)
		return
	}
	data := make([]orderResponse, len(orders))
	for i := range orders {
		data[i] = toResponse(&orders[i])
	}
	c.JSON(http.StatusOK, gin.H{"data": data, "meta": gin.H{"page": page, "per_page": perPage, "total": total}})
}

// pagination reads page and per_page. It answers with 400 and returns false if they are invalid.
func pagination(c *gin.Context) (page, perPage int, ok bool) {
	page, pageOK := queryInt(c, "page", 1, maxPage)
	perPage, perPageOK := queryInt(c, "per_page", defaultPerPage, maxPerPage)
	if !pageOK || !perPageOK {
		respondInvalid(c, map[string]any{"page": "must be at least 1", "per_page": fmt.Sprintf("must be between 1 and %d", maxPerPage)})
		return 0, 0, false
	}
	return page, perPage, true
}

func queryInt(c *gin.Context, name string, fallback, limit int) (int, bool) {
	value, present := c.GetQuery(name)
	if !present {
		return fallback, true
	}
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= 1 && n <= limit
}
