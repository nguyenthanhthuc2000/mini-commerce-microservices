# Architecture

> Related: [database-schema.md](database-schema.md) · [api-contracts.md](api-contracts.md) · [event-contracts.md](event-contracts.md) · [roadmap.md](roadmap.md)

## 1. Architectural goals

- Each service owns one bounded context and one database.
- Order placement is a **choreographed saga over RabbitMQ**: Order and Inventory never call each other over REST.
- Never oversell, even when 1000 orders compete for the last unit of a product.
- Every step tolerates duplicate requests, duplicate messages, out-of-order messages, and service/broker restarts.

## 2. Components

| Component | Technology | Database | Responsibility |
|---|---|---|---|
| Frontend | React + TypeScript + Vite | — | User interface |
| API Gateway | Nginx | — | Routing, blocking `/internal/*`, setting `X-Correlation-ID` |
| Auth Service | Laravel | MySQL `auth_db` | Users, registration, login, issuing JWTs (RS256) |
| Product Service | Laravel | MySQL `product_db` | Categories, products, prices |
| Order Service | Go + Gin + pgx | PostgreSQL `order_db` | Orders, order items, order status |
| Inventory Service | Go + Gin + pgx | PostgreSQL `inventory_db` | Stock, reservations |
| Message Broker | RabbitMQ | — | Events between Order and Inventory |
| Cache *(should have)* | Redis | — | Product list cache for Product Service |

One MySQL container hosts two logical databases; PostgreSQL likewise. Each service has its own DB user with privileges on its own database only.

Laravel runs on php-fpm plus a web server inside the container (e.g. the `serversideup/php:8.3-fpm-nginx` image) or on Octane. **Do not use `php artisan serve`**: it handles one request at a time and collapses immediately under the load test.

## 3. Overview diagram

```mermaid
flowchart TB
    FE[React + TypeScript] --> GW[Nginx API Gateway]

    GW -->|/api/auth| AUTH[Auth Service - Laravel]
    GW -->|/api/products, /api/categories| PRODUCT[Product Service - Laravel]
    GW -->|/api/orders| ORDER[Order Service - Go]
    GW -->|/api/inventory| INVENTORY[Inventory Service - Go]

    AUTH --> AUTHDB[(MySQL: auth_db)]
    PRODUCT --> PRODUCTDB[(MySQL: product_db)]
    ORDER --> ORDERDB[(PostgreSQL: order_db)]
    INVENTORY --> INVENTORYDB[(PostgreSQL: inventory_db)]

    ORDER -->|REST /internal/products| PRODUCT
    PRODUCT -.-> REDIS[(Redis cache)]

    ORDER <-->|order.* / inventory.*| MQ[RabbitMQ<br/>exchange: commerce.events]
    INVENTORY <-->|order.* / inventory.*| MQ
```

## 4. Communication

### 4.1. Synchronous (REST)

| From | To | Purpose |
|---|---|---|
| Frontend | All services via Nginx | Public API |
| Order | Product `GET /internal/products?ids=` | Fetch name, price and status to snapshot into the order |

Rules for every internal call:

- 2-second timeout via `context.Context`.
- At most 1 retry, only for network errors / `503`, with backoff.
- Cap concurrent outbound requests (semaphore) so the service returns `503` quickly instead of hanging.
- `http.Transport.MaxIdleConnsPerHost` around 100 (the default is 2).

### 4.2. Asynchronous (RabbitMQ)

Order and Inventory communicate only through events on the `commerce.events` topic exchange. Contracts, queues, retry and DLQ are specified in [event-contracts.md](event-contracts.md).

| Event | Publisher | Consumer | Effect |
|---|---|---|---|
| `order.created` | Order | Inventory | Reserve every item in the order |
| `order.cancelled` | Order | Inventory | Release the reservation (if any) |
| `inventory.reserved` | Inventory | Order | Order → `CONFIRMED` |
| `inventory.reservation_failed` | Inventory | Order | Order → `REJECTED` |

## 5. Business flows

### 5.1. Creating an order

```mermaid
sequenceDiagram
    participant UI as React
    participant O as Order Service
    participant P as Product Service
    participant ODB as order_db
    participant MQ as RabbitMQ
    participant I as Inventory Service
    participant IDB as inventory_db

    UI->>O: POST /api/orders + JWT + Idempotency-Key
    O->>ODB: (user_id, idempotency_key) already exists?
    alt Exists
        O-->>UI: 202 + existing order (or 422 if the body differs)
    else New
        O->>P: GET /internal/products?ids=... (2s timeout)
        P-->>O: name, price, status
        O->>ODB: TX: order PENDING + items + outbox(order.created)
        O-->>UI: 202 Accepted {id, status: PENDING}
    end

    Note over O,MQ: Outbox relay (background goroutine)
    O->>MQ: publish order.created (publisher confirm)

    MQ->>I: order.created
    I->>IDB: TX: dedupe + advisory lock + reserve + outbox
    alt Enough stock
        I->>MQ: inventory.reserved
        MQ->>O: UPDATE ... WHERE status='PENDING' → CONFIRMED
    else Insufficient stock / no stock row
        I->>MQ: inventory.reservation_failed
        MQ->>O: UPDATE ... WHERE status='PENDING' → REJECTED
    end

    loop Poll every 1s, up to ~30s
        UI->>O: GET /api/orders/:id
    end
```

### 5.2. Cancelling an order

1. `POST /api/orders/:id/cancel`. Allowed only from `PENDING` or `CONFIRMED`.
2. In one transaction: `UPDATE orders SET status='CANCELLED' WHERE id=$1 AND status IN ('PENDING','CONFIRMED')` and write `order.cancelled` to the outbox.
3. Inventory receives `order.cancelled`: writes a tombstone to `cancelled_orders`, moves `RESERVED` reservations to `RELEASED`, and returns the quantity to `stocks`.

The order becomes `CANCELLED` immediately; returning stock is eventually consistent.

### 5.3. Orders stuck in PENDING

A job in Order Service runs every 30 seconds:

```sql
UPDATE orders SET status = 'REJECTED', reject_reason = 'TIMEOUT', updated_at = now()
WHERE status = 'PENDING' AND created_at < now() - interval '2 minutes'
RETURNING id;
```

For each timed-out order, write `order.cancelled` to the outbox in the **same transaction**. That way, if Inventory reserves late, the stock still comes back.

### 5.4. Order state machine

```mermaid
stateDiagram-v2
    [*] --> PENDING
    PENDING --> CONFIRMED: inventory.reserved
    PENDING --> REJECTED: inventory.reservation_failed / timeout
    PENDING --> CANCELLED: user cancel
    CONFIRMED --> CANCELLED: user cancel
    REJECTED --> [*]
    CANCELLED --> [*]
```

Every transition is `UPDATE ... WHERE status = <source state>`. If no row is affected, the event is stale: ACK and ignore it. Example: an `inventory.reserved` arriving after the user cancelled must not turn the order into `CONFIRMED`; Inventory releases the stock itself when it receives `order.cancelled`.

There is no payment yet, so a successful reservation means the stock is taken for that order. Adding payment later requires a `COMMITTED` state and a reservation expiry.

## 6. Correctness mechanisms

| Problem | Mechanism |
|---|---|
| DB commit succeeds but publish fails (or the reverse) | **Transactional Outbox** in Order and Inventory. Events are written in the same transaction as the business data; a relay publishes them later. |
| Client sends a duplicate request | Unique `(user_id, idempotency_key)` on `orders` + `request_hash`. |
| Broker delivers a duplicate message | `processed_events(event_id PK)` written in the same transaction as the handling. |
| Overselling | `UPDATE stocks ... WHERE available_quantity >= n` + `CHECK (available_quantity >= 0)`. |
| Deadlock when reserving several products | Always process items in ascending `product_id` order. |
| `order.created` and `order.cancelled` for the same order handled in parallel | `pg_advisory_xact_lock(hashtext(order_id))` at the start of both handlers. |
| `order.cancelled` arrives before `order.created` | `cancelled_orders` tombstone; the `order.created` handler sees it and does not reserve. |
| Inventory never answers | PENDING timeout job (section 5.3). |
| RabbitMQ restarts | Go services reconnect connection/channel automatically; the outbox keeps events until they can be published. |

### 6.1. Reservation algorithm (Inventory, `order.created` handler)

```text
BEGIN
  INSERT INTO processed_events(event_id) ON CONFLICT DO NOTHING
  if 0 rows → COMMIT, ACK (already handled)

  SELECT pg_advisory_xact_lock(hashtext(order_id))
  if order_id is in cancelled_orders → COMMIT, ACK (already cancelled)

  SAVEPOINT reserve
  for each item (sorted by product_id):
      UPDATE stocks SET available -= q, reserved += q
      WHERE product_id = $1 AND available_quantity >= q
      if 0 rows → ROLLBACK TO SAVEPOINT reserve
                  INSERT outbox inventory.reservation_failed (reason, product_id)
                  COMMIT, ACK, stop
      INSERT inventory_reservations (order_id, product_id, q, 'RESERVED')

  INSERT outbox inventory.reserved
COMMIT
ACK
```

A transient DB error (timeout, lost connection) rolls back the whole transaction, including `processed_events`, and the message goes to retry.

### 6.2. Outbox relay

- Background goroutine, runs every 500ms or when notified of a new event.
- Each round: `BEGIN` → `SELECT ... WHERE published_at IS NULL ORDER BY created_at LIMIT 50 FOR UPDATE SKIP LOCKED` → publish each event with **publisher confirms** (5s timeout) → `UPDATE published_at = now()` → `COMMIT`.
- A small batch and a short timeout keep row-lock duration bounded; `SKIP LOCKED` lets several replicas run side by side.
- Published but crashed before commit → the event is sent again. Acceptable because consumers are idempotent (at-least-once).
- A cleanup job deletes published outbox rows and `processed_events` older than 7 days.

## 7. Architecture rules

- Never query another service's database; no foreign keys across services.
- Never trust prices from the frontend; prices come from Product Service and are snapshotted into `order_items`.
- Money is `BIGINT` (unit: VND). Never `float64` for money.
- UUIDv7 for orders, reservations, and events.
- Never assume a message is delivered exactly once or in order.
- No single transaction spans multiple services.
- Go services share structural conventions only, never business logic.

## 8. Security

- Auth signs JWTs with **RS256**. Product, Order and Inventory verify them with the public key mounted into the container (`./secrets/jwt/public.pem`, gitignored, generated by a script).
- Claims: `sub` (user id), `iss = auth-service`, `aud = mini-commerce`, `iat`, `exp`, `jti`, `role` (`USER` / `ADMIN`).
- Access tokens live 60 minutes with no blacklist. Logout = the client discards the token. This is a deliberate trade-off for the demo; a real system should use short access tokens plus a refresh token in an `HttpOnly` cookie.
- The frontend keeps the token in memory + `sessionStorage`; never store passwords or sensitive data.
- Nginx returns `404` for every external `/internal/*` path. `/internal/*` endpoints are reachable only inside the Docker network.
- Write endpoints of Product and Inventory require `role = ADMIN`.

## 9. Observability

- Nginx generates `X-Correlation-ID` (`$request_id`) when the client does not send one and forwards it upstream.
- Services log structured JSON (`slog` in Go, Monolog JSON in Laravel), always including `correlation_id`, and `order_id` when available.
- `correlation_id` is carried into the outbox, the event envelope, and AMQP headers, so a single order can be traced from HTTP through every consumer.
- Each Go service exposes `GET /health` (alive) and `GET /ready` (DB + RabbitMQ reachable). Docker Compose uses healthchecks + `depends_on: condition: service_healthy`.

## 10. Failure scenarios

| Situation | Expected behavior |
|---|---|
| Product Service down | `POST /api/orders` returns `503 PRODUCT_SERVICE_UNAVAILABLE` within 2s; no order is created. |
| RabbitMQ down | Order still returns `202`; events wait in the outbox; once the broker is back, the relay catches up and orders proceed. |
| Inventory down | Messages wait in the queue and are processed when Inventory comes back. After 2 minutes → order `REJECTED (TIMEOUT)` + `order.cancelled`. |
| Inventory Postgres has a transient error | Message goes to the retry queue, up to 3 times, then to the DLQ. |
| Malformed message (bad JSON, unknown version) | Straight to the DLQ, no retry. |
| 1000 orders for a product with 1 unit left | Exactly 1 `CONFIRMED`, the rest `REJECTED`, stock never negative. See [roadmap.md](roadmap.md#5-required-test-scenarios). |
