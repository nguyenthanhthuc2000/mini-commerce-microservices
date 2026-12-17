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
| Cache | Redis | — | Public product list of Product Service. Optional at runtime: without it the list comes from MySQL |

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

- 2-second **total** budget via one `context.Context`, covering the semaphore wait, every attempt, and the backoff.
- At most 1 retry, only when an attempt fails fast (connection error / `503`) and the budget still allows it. A timeout is not retried: the budget is already spent.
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

Every order is **cash on delivery (COD)**: there is no payment step, so a successful reservation confirms the order immediately and the stock is taken for it. Collecting the cash and delivery are not modelled. This also lets load tests create many orders at once without a payment dependency.

Online payment is planned for Phase 2 as a second method next to COD. For online orders only, it adds an `AWAITING_PAYMENT` order status, a payment deadline, and a `COMMITTED` reservation status; see [payment-phase.md](payment-phase.md).

## 6. Correctness mechanisms

| Problem | Mechanism |
|---|---|
| DB commit succeeds but publish fails (or the reverse) | **Transactional Outbox** in Order and Inventory. Events are written in the same transaction as the business data; a relay publishes them later. |
| Client sends a duplicate request | Unique `(user_id, idempotency_key)` on `orders` + `request_hash`, compared both on lookup and after losing an insert race. |
| Broker delivers a duplicate message | `processed_events(event_id PK)` written in the same transaction as the handling. |
| Overselling | `UPDATE stocks ... WHERE available_quantity >= n` + `CHECK (available_quantity >= 0)`. |
| Deadlock between orders sharing several products | Reserve **and release** lock `stocks` rows in ascending `product_id` order. |
| `order.created` and `order.cancelled` for the same order handled in parallel | `pg_advisory_xact_lock(hashtext(order_id::text))` at the start of both handlers. |
| `order.cancelled` arrives before `order.created` | `cancelled_orders` tombstone; the `order.created` handler sees it and does not reserve. |
| Inventory never answers | PENDING timeout job (section 5.3). |
| RabbitMQ restarts | Go services reconnect connection/channel automatically; the outbox keeps events until they can be published. |

### 6.1. Reservation algorithm (Inventory, `order.created` handler)

```text
BEGIN
  INSERT INTO processed_events(event_id) ON CONFLICT DO NOTHING
  if 0 rows → COMMIT, ACK (already handled)

  SELECT pg_advisory_xact_lock(hashtext(order_id::text))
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

Any DB error rolls back the whole transaction, including `processed_events`. A transient error sends the message to retry; an unreachable DB pauses the consumer ([event-contracts.md §4](event-contracts.md#4-consumer-rules)).

### 6.2. Outbox relay

- Background goroutine, runs every 500ms or when notified of a new event.
- Each round: `BEGIN` → `SELECT ... WHERE published_at IS NULL AND next_attempt_at <= now() ORDER BY created_at LIMIT 50 FOR UPDATE SKIP LOCKED` → publish the batch with **publisher confirms** (5s timeout for the whole batch) → `UPDATE published_at = now()` for confirmed rows → `COMMIT`. After a full batch, start the next round immediately.
- A row the broker rejects, returns, or does not confirm gets `attempts + 1`, `last_error`, and a later `next_attempt_at` (5s, doubling, capped at 60s). Without this, 50 events that always fail would fill every batch and block all newer ones.
- If the broker connection is down, end the round without touching any row: the events are not at fault and must go out as soon as it is back.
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
- Write endpoints of Product and Inventory, and everything under `/api/admin/`, require `role = ADMIN`. The web app hides the admin pages from customers, but only the services enforce the role.

## 9. Observability

- Nginx generates `X-Correlation-ID` (`$request_id`) when the client sends none or an invalid one (allowed: 1–64 characters of `A-Z a-z 0-9 . _ -`) and forwards it upstream.
- Services log structured JSON (`slog` in Go, Monolog JSON in Laravel), always including `correlation_id`, and `order_id` when available.
- `correlation_id` is carried into the outbox, the event envelope, and AMQP headers, so a single order can be traced from HTTP through every consumer.
- Each Go service exposes `GET /health` (alive) and `GET /ready` (DB + RabbitMQ reachable). Docker Compose uses healthchecks + `depends_on: condition: service_healthy`.

## 10. Failure scenarios

| Situation | Expected behavior |
|---|---|
| Product Service down | `POST /api/orders` returns `503 PRODUCT_SERVICE_UNAVAILABLE` within 2s; no order is created. |
| RabbitMQ down | Order still returns `202`; events wait in the outbox; once the broker is back, the relay catches up and orders proceed. Orders older than 2 minutes are already `REJECTED (TIMEOUT)`; their `order.cancelled` follows. |
| Inventory down | Messages wait in the queue and are processed when Inventory comes back. After 2 minutes → order `REJECTED (TIMEOUT)` + `order.cancelled`. |
| Inventory Postgres has a transient error (deadlock, statement timeout) | Message goes to the retry queue, up to 3 times, then to the DLQ. |
| Inventory Postgres is down | The consumer pauses and messages stay in the queue, nothing goes to the DLQ. It resumes once the DB is back. |
| Malformed message (bad JSON, unknown version) | Straight to the DLQ, no retry. |
| Redis down | The product list is read from MySQL and product writes still succeed. A write made while Redis is unreachable may take up to 60 seconds to show in the list; order prices are never cached. |
| 1000 orders for a product with 1 unit left | Exactly 1 `CONFIRMED`, the rest `REJECTED`, stock never negative. See [roadmap.md](roadmap.md#5-required-test-scenarios). |

## 11. Deploying one service

Each service can be deployed on its own: no shared tables, and Order and Inventory only meet in RabbitMQ.

```bash
docker compose up -d --build --no-deps order-service
```

With one replica, Compose causes a few seconds of downtime while it replaces the container. Zero downtime needs several replicas replaced one at a time, which Compose does not do by itself.

### 11.1. Impact while a service is down

| Service | Impact |
|---|---|
| Auth | No login or registration; existing tokens keep working. |
| Product | No catalog; `POST /api/orders` returns `503`. Existing orders keep progressing. |
| Order | Orders cannot be created or read; events from Inventory wait in the queue. |
| Inventory | Stock cannot be read; orders are still accepted and their events wait. After 2 minutes they become `REJECTED (TIMEOUT)`. |

### 11.2. Order of steps

1. **Topology**, if it changed. `definitions.json` is loaded only when RabbitMQ starts, so import it into the running broker: `docker compose exec rabbitmq rabbitmqctl import_definitions /etc/rabbitmq/definitions.d/definitions.json`. Importing adds objects; it does not remove old ones or change the arguments of an existing queue (create a queue with a new name instead).
2. **Migrations** that only add things.
3. **Consumers** of a new event or version.
4. **Publishers** of that event.
5. **Cleanup** in a later deployment: drop old columns, queues, and event versions once nothing uses them.

### 11.3. Compatibility rules

- Old and new code may run against the same schema, so a migration must work with the version already running. To rename or drop a column: add the new one, deploy code that uses it, and drop the old one in a later deployment.
- Events follow [event-contracts.md §5](event-contracts.md#5-versioning): adding an optional field is safe; anything else runs two versions side by side. REST APIs follow the same rule.
- Go services need up to 20 seconds to shut down cleanly, but Docker kills a container after 10 seconds by default. Set `stop_grace_period: 30s`. If a service is killed anyway, unacknowledged messages are redelivered, but in-flight HTTP requests are cut off.
- Nginx must re-resolve service names, because a replaced container may get a new IP address. Otherwise the gateway returns `502` for a healthy service.
- There is a single JWT key pair, so replacing it means updating all four services together and logging every user out. Accepted for the demo; a real system would publish several keys identified by `kid`.
