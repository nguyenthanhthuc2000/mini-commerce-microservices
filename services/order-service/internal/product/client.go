// Package product is the client for the Product Service, the only synchronous dependency.
package product

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/logger"
	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/order-service/internal/model"
)

const (
	defaultBudget  = 2 * time.Second
	maxAttempts    = 2
	retryBackoff   = 100 * time.Millisecond
	maxConcurrent  = 100
	maxResponse    = 1 << 20
	maxUnitPrice   = int64(1_000_000_000_000) // keeps order totals far from overflowing int64
	activeStatus   = "ACTIVE"
	correlationKey = "X-Correlation-ID"
)

// errRetryable marks a failure that happened fast enough to be worth one more attempt.
var errRetryable = errors.New("retryable")

// Client looks products up in batches.
type Client struct {
	baseURL string
	http    *http.Client
	slots   chan struct{}
	budget  time.Duration
}

// NewClient returns a client for the given base URL.
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http: &http.Client{Transport: &http.Transport{
			DialContext:         (&net.Dialer{Timeout: time.Second}).DialContext,
			MaxIdleConns:        maxConcurrent,
			MaxIdleConnsPerHost: maxConcurrent,
			IdleConnTimeout:     90 * time.Second,
		}},
		slots:  make(chan struct{}, maxConcurrent),
		budget: defaultBudget,
	}
}

// GetProducts returns the products that exist, keyed by id. Every failure, including running
// out of the time budget, is reported as model.ErrProductServiceUnavailable.
func (c *Client) GetProducts(ctx context.Context, ids []int64) (map[int64]model.Product, error) {
	// One budget covers waiting for a slot, every attempt and the backoff
	ctx, cancel := context.WithTimeout(ctx, c.budget)
	defer cancel()

	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: too many concurrent lookups", model.ErrProductServiceUnavailable)
	}

	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		var products map[int64]model.Product
		products, err = c.fetch(ctx, ids)
		if err == nil {
			return products, nil
		}
		logger.From(ctx).WarnContext(ctx, "product lookup failed", "attempt", attempt, "error", err)
		if !errors.Is(err, errRetryable) || attempt == maxAttempts {
			break
		}
		select {
		case <-time.After(retryBackoff):
		case <-ctx.Done():
			return nil, fmt.Errorf("%w: %w", model.ErrProductServiceUnavailable, ctx.Err())
		}
	}
	return nil, fmt.Errorf("%w: %w", model.ErrProductServiceUnavailable, err)
}

type response struct {
	Data []struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Price  int64  `json:"price"`
		Status string `json:"status"`
	} `json:"data"`
}

func (c *Client) fetch(ctx context.Context, ids []int64) (map[int64]model.Product, error) {
	list := make([]string, len(ids))
	for i, id := range ids {
		list[i] = strconv.FormatInt(id, 10)
	}
	url := c.baseURL + "/internal/products?ids=" + strings.Join(list, ",")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set(correlationKey, logger.CorrelationID(ctx))

	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil { // the budget is spent, retrying cannot help
			return nil, fmt.Errorf("call product service: %w", err)
		}
		return nil, fmt.Errorf("%w: call product service: %w", errRetryable, err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode == http.StatusServiceUnavailable {
		return nil, fmt.Errorf("%w: status %d", errRetryable, res.StatusCode)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", res.StatusCode)
	}

	var body response
	if err := json.NewDecoder(io.LimitReader(res.Body, maxResponse)).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	products := make(map[int64]model.Product, len(body.Data))
	for _, p := range body.Data {
		if p.Price < 0 || p.Price > maxUnitPrice || p.Name == "" {
			return nil, fmt.Errorf("product %d has an invalid name or price", p.ID)
		}
		products[p.ID] = model.Product{ID: p.ID, Name: p.Name, Price: p.Price, Active: p.Status == activeStatus}
	}
	return products, nil
}
