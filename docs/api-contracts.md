# API Contracts

> Related: [architecture.md](architecture.md) · [event-contracts.md](event-contracts.md) · [database-schema.md](database-schema.md)

Base URL through the gateway: `http://localhost`.

Each service keeps an OpenAPI 3.1 spec of its endpoints in `services/<service>/openapi.yaml`. Swagger UI shows all four at http://localhost:8090 (`API_DOCS_PORT`, also at http://localhost/docs/), each service alone on ports 8091 (Auth), 8092 (Product), 8093 (Order) and 8094 (Inventory), and can call the API through the gateway (log in, then **Authorize** with the token). This file stays the contract: a change to an endpoint updates this file and the spec in the same commit. A test in each service fails when the spec and the routes the service serves differ, and `make lint-openapi` validates the specs.

## 1. Conventions

### 1.1. Headers

| Header | Required | Meaning |
|---|---|---|
| `Authorization: Bearer <JWT>` | Authenticated endpoints | RS256 JWT issued by Auth |
| `Idempotency-Key` | `POST /api/orders` | 8–100 characters, unique per user |
| `X-Correlation-ID` | No | 1–64 characters of `A-Z a-z 0-9 . _ -`; Nginx generates one if it is missing or invalid; echoed in the response |

### 1.2. Success response

```json
{ "data": { } }
```

Paginated list:

```json
{
  "data": [ ],
  "meta": { "page": 1, "per_page": 20, "total": 135 }
}
```

### 1.3. Error response

```json
{
  "error": {
    "code": "INSUFFICIENT_STOCK",
    "message": "Product 101 is out of stock",
    "details": { }
  }
}
```

### 1.4. HTTP status codes

| Status | When |
|---|---|
| 200 | Success |
| 201 | Resource created synchronously (product, user) |
| 202 | Accepted, processed asynchronously (order) |
| 400 | Malformed request / validation failed |
| 401 | Missing or invalid token |
| 403 | Insufficient permissions |
| 404 | Not found (including another user's order) |
| 409 | State conflict |
| 422 | Valid request that breaks a business rule |
| 429 | Too many attempts; `Retry-After` gives the seconds to wait |
| 500 | Unexpected error |
| 503 | A dependency is not responding / overloaded |

### 1.5. Error codes

| Code | Status | Source |
|---|---|---|
| `VALIDATION_ERROR` | 400 | All services |
| `UNAUTHENTICATED` | 401 | All services |
| `FORBIDDEN` | 403 | All services |
| `NOT_FOUND` | 404 | All services |
| `INTERNAL_ERROR` | 500 | All services |
| `EMAIL_TAKEN` | 409 | Auth |
| `INVALID_CREDENTIALS` | 401 | Auth |
| `TOO_MANY_REQUESTS` | 429 | Auth: register and login, per client address and per email |
| `PRODUCT_NOT_FOUND` | 422 | Order (on create) |
| `PRODUCT_INACTIVE` | 422 | Order |
| `IDEMPOTENCY_KEY_REUSED` | 422 | Order: same key, different body |
| `ORDER_NOT_CANCELLABLE` | 409 | Order |
| `STOCK_WOULD_BE_NEGATIVE` | 409 | Inventory: adjustment below zero |
| `PRODUCT_SERVICE_UNAVAILABLE` | 503 | Order |
| `SERVICE_UNAVAILABLE` | 502/503/504 | Gateway: upstream down or timed out |

`INSUFFICIENT_STOCK` is no longer an HTTP error: it is the order's `reject_reason` (see section 5).

## 2. Gateway routing (Nginx)

| Path | Upstream |
|---|---|
| `/api/auth/` | `auth-service` |
| `/api/products`, `/api/categories`, `/api/admin/products` | `product-service` |
| `/api/orders`, `/api/admin/orders` | `order-service` |
| `/api/inventory/` | `inventory-service` |
| `/docs/` | `api-docs` (Swagger UI and the four specs) |
| `/internal/` | **404**, never exposed |
| `/` | frontend |

## 3. Auth Service — Laravel

| Method | Endpoint | Auth | Description |
|---|---|---|---|
| POST | `/api/auth/register` | — | Register |
| POST | `/api/auth/login` | — | Log in, receive a JWT |
| GET | `/api/auth/me` | User | Current user |

There is no logout endpoint: tokens are stateless and the client discards them (see [architecture.md §8](architecture.md#8-security)).

**Register** `POST /api/auth/register` → `201`

```json
{ "name": "Demo User", "email": "user@example.com", "password": "password123" }
```

**Login** `POST /api/auth/login` → `200`

```json
{ "email": "user@example.com", "password": "password123" }
```

```json
{
  "data": {
    "access_token": "<jwt>",
    "token_type": "Bearer",
    "expires_in": 3600,
    "user": { "id": 1001, "name": "Demo User", "email": "user@example.com", "role": "USER" }
  }
}
```

## 4. Product Service — Laravel

| Method | Endpoint | Auth | Description |
|---|---|---|---|
| GET | `/api/products` | — | List: `search`, `category_id`, `page`, `per_page` (≤ 100) |
| GET | `/api/products/{id}` | — | Detail |
| POST | `/api/products` | Admin | Create |
| PUT | `/api/products/{id}` | Admin | Update |
| DELETE | `/api/products/{id}` | Admin | Set `INACTIVE` |
| GET | `/api/admin/products` | Admin | List including `INACTIVE`: `search` (name or SKU), `status`, `page`, `per_page` (≤ 100) |
| GET | `/api/admin/products/{id}` | Admin | Detail, also of an `INACTIVE` product |
| GET | `/api/categories` | — | List categories |
| GET | `/internal/products?ids=101,102` | Internal | Batch lookup for Order Service, max 50 ids |

`GET /api/products` is cached for up to 60 seconds. Creating, updating or deactivating a product drops the cache, so the change shows in the next request. The other endpoints are never cached.

**Create product** `POST /api/products` → `201`

```json
{
  "category_id": 1,
  "sku": "IPHONE-16-001",
  "name": "iPhone 16",
  "price": 20000000,
  "description": "Demo product"
}
```

A product in a response:

```json
{
  "data": {
    "id": 101, "category_id": 1, "sku": "IPHONE-16-001", "name": "iPhone 16",
    "description": "Demo product", "price": 20000000, "status": "ACTIVE"
  }
}
```

- `price` is at most 1,000,000,000,000. A `sku` that is already used → `400 VALIDATION_ERROR` with `details.sku`.
- The public list and detail show `ACTIVE` products only; an `INACTIVE` one → `404`. Admins see every product through `/api/admin/products`.
- `PUT` takes the same fields without `sku` (immutable, sending it → `400`), plus an optional `status` that can make a product `ACTIVE` again.
- `DELETE` returns the product with `status = INACTIVE`.

**Categories** `GET /api/categories` → `200`: `{ "data": [{ "id": 1, "name": "Phones", "slug": "phones" }] }`

**Internal batch lookup** `GET /internal/products?ids=101,102` → `200`

Includes `INACTIVE` products so Order can tell "does not exist" from "discontinued". Unknown ids are simply absent from the array.

```json
{
  "data": [
    { "id": 101, "name": "iPhone 16", "price": 20000000, "status": "ACTIVE" },
    { "id": 102, "name": "AirPods 4", "price": 5000000, "status": "ACTIVE" }
  ]
}
```

## 5. Order Service — Go

| Method | Endpoint | Auth | Description |
|---|---|---|---|
| POST | `/api/orders` | User | Create an order (asynchronous) |
| GET | `/api/orders` | User | Current user's orders, `page`, `per_page` |
| GET | `/api/orders/{id}` | User | Detail; another user's order → `404` |
| POST | `/api/orders/{id}/cancel` | User | Cancel an order |
| GET | `/api/admin/orders` | Admin | Orders of every user: `status`, `page`, `per_page` (≤ 100) |
| GET | `/api/admin/orders/{id}` | Admin | Detail of any order |

### 5.1. Create an order

```http
POST /api/orders
Authorization: Bearer <JWT>
Idempotency-Key: checkout-abc-001
Content-Type: application/json
```

```json
{
  "items": [
    { "product_id": 101, "quantity": 2 },
    { "product_id": 102, "quantity": 1 }
  ]
}
```

All orders are cash on delivery; there is no payment field in the request (see [architecture.md §5.4](architecture.md#54-order-state-machine)).

Validation: 1–20 items, `quantity` 1–100, no duplicate `product_id`.

Response `202 Accepted`, header `Location: /api/orders/{id}`:

```json
{
  "data": {
    "id": "019a1234-5678-7000-8000-123456789abc",
    "order_code": "ORD-20261214-000123",
    "status": "PENDING",
    "reject_reason": null,
    "total_amount": 45000000,
    "items": [
      { "product_id": 101, "product_name": "iPhone 16", "unit_price": 20000000, "quantity": 2, "subtotal": 40000000 },
      { "product_id": 102, "product_name": "AirPods 4", "unit_price": 5000000,  "quantity": 1, "subtotal": 5000000 }
    ],
    "created_at": "2026-12-14T10:00:00Z"
  }
}
```

Idempotency:

| Situation | Result |
|---|---|
| New key | Create the order, `202` |
| Used key, same body (same `request_hash`) | Return the existing order, `202`, nothing new created |
| Used key, different body | `422 IDEMPOTENCY_KEY_REUSED` |
| Two concurrent requests with the same key | `INSERT ... ON CONFLICT DO NOTHING`; the losing request reads back the existing order and compares `request_hash`: same body → `202`, different body → `422` |

### 5.2. Get an order

`GET /api/orders/{id}` → `200`, same schema as above. The frontend polls this endpoint every second until `status` is no longer `PENDING` (up to about 30 seconds).

| `status` | `reject_reason` |
|---|---|
| `PENDING` | `null` |
| `CONFIRMED` | `null` |
| `REJECTED` | `INSUFFICIENT_STOCK`, `PRODUCT_NOT_FOUND`, `TIMEOUT` |
| `CANCELLED` | `null` |

### 5.3. Cancel an order

`POST /api/orders/{id}/cancel`

| Current status | Result |
|---|---|
| `PENDING`, `CONFIRMED` | `200`, `status = CANCELLED` |
| `CANCELLED` | `200` (idempotent) |
| `REJECTED` | `409 ORDER_NOT_CANCELLABLE` |

### 5.4. Orders for admins

`GET /api/admin/orders` and `GET /api/admin/orders/{id}` use the schema of 5.1 plus `"user_id": 1001`. Newest first; an unknown `status` → `400`. They are read-only: an admin cannot cancel a customer's order. `/api/orders` stays limited to the caller's own orders, for admins as well.

## 6. Inventory Service — Go

| Method | Endpoint | Auth | Description |
|---|---|---|---|
| GET | `/api/inventory/stocks?product_ids=101,102` | — | Available stock, max 50 ids |
| POST | `/api/inventory/stocks/{productId}/adjustments` | Admin | Stock intake / adjustment |

There are no REST endpoints for reserve/release: those happen through events only.

**Get stock** → `200`. Products without a stock row return `available_quantity: 0`.

```json
{
  "data": [
    { "product_id": 101, "available_quantity": 8 },
    { "product_id": 102, "available_quantity": 0 }
  ]
}
```

**Adjust stock** → `200`

Uses a `delta` (add/subtract) instead of an absolute value, so it never overwrites in-flight reservations. Creates the stock row if missing. A negative result → `409 STOCK_WOULD_BE_NEGATIVE`.

`delta` is a non-zero integer between -1,000,000 and 1,000,000; `reason` is required (1–255 characters). Each adjustment is stored in `stock_adjustments` with the admin's user id, in the same transaction as the stock change.

```json
{ "delta": 50, "reason": "Initial stock intake" }
```

```json
{ "data": { "product_id": 101, "available_quantity": 58, "reserved_quantity": 2 } }
```

## 7. Health checks

Each service (not routed through the gateway):

| Endpoint | Meaning |
|---|---|
| `GET /health` | Process is alive |
| `GET /ready` | DB (and RabbitMQ for Go services) reachable |
