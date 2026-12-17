---
paths:
  - "services/product-service/**"
---

# Product Service

Owns: `categories`, `products` in `product_db`. Contract: `docs/api-contracts.md` §4.

## Responsibilities

- Catalog: categories, products, prices, active/inactive status.
- Serve `GET /internal/products?ids=` to Order Service.
- No stock data (that is Inventory). No order data.

## Rules

- Products are never hard-deleted. `DELETE /api/products/{id}` sets `status = INACTIVE`. No `SoftDeletes` trait either: status is the single source of truth.
- `sku` is unique and immutable after creation.
- Price: `int` ≥ 0, validated in Form Requests. Changing a price never affects existing orders (they hold a snapshot); do not try to sync anything to Order.
- Public list/detail endpoints return only `ACTIVE` products. Admin endpoints and `/internal/products` see all.
- `/internal/products`:
  - Defined in `routes/internal.php`, no JWT, max 50 ids, returns `id, name, price, status` only.
  - Returns `INACTIVE` products too; unknown ids are simply absent.
  - Single `whereIn` query; target p95 < 50ms. It sits on the order hot path.
- Search: `name LIKE ?` with a bound parameter (or FULLTEXT); never interpolate input into SQL.
- Cache: `ProductListCache` keeps the public product list in Redis for 60 seconds, keyed by query params. Every code path that writes products calls `invalidate()` after the commit. Redis is optional: its failure must never fail a request. Never cache `/internal/products` (prices must be current).
