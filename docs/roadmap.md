# Roadmap — 14 days

> Related: [architecture.md](architecture.md) · [database-schema.md](database-schema.md) · [api-contracts.md](api-contracts.md) · [event-contracts.md](event-contracts.md) · [coding-standards.md](coding-standards.md)

Duration: 14 days, about 3–4 hours a day.

## 1. Learning goals

- Bounded contexts, database per service.
- Synchronous REST with timeouts and bounded retries.
- Event-driven design with RabbitMQ: choreographed saga, Transactional Outbox, retry, DLQ.
- SQL transactions, row locking, advisory locks, preventing overselling.
- Idempotency at both the HTTP and the consumer level.
- RS256 JWT between Laravel and Go.
- Docker Compose, integration tests, load tests, structured logging.

## 2. Scope

### Must have

- Database per service.
- RS256 JWT.
- Order flow over RabbitMQ: `order.created` → `inventory.reserved` / `reservation_failed`; cancellation via `order.cancelled`.
- Transactional Outbox in Order and Inventory.
- Idempotent consumers, retry, DLQ.
- Timeout for PENDING orders.
- No overselling with 1000 concurrent orders.
- Docker Compose, integration tests, README.

### Should have

- Redis cache for the product list.
- Circuit breaker for Order → Product.
- Prometheus / Grafana, OpenTelemetry.

### Out of scope

- Online payment: planned for [Phase 2](#7-phase-2--payment), after Day 14. Until then every order is cash on delivery.
- Shipping, promotions.
- Refresh tokens, token blacklist.
- Events from Laravel (`product.created`): admins create stock through the stock adjustment API.

**Principle:** answering the *consistency*, *concurrency* and *failure* questions well matters more than adding CRUD endpoints.

## 3. Day-by-day plan

### Sprint 1 — Backend and event flow (Day 1–7)

Goal: end-to-end ordering through the API, with RabbitMQ in the main flow.

#### Day 1 — Infrastructure

- [ ] Create the repository following the structure in the [README](../README.md#repository-structure).
- [ ] `docker-compose.yml`: MySQL 8, PostgreSQL 16, RabbitMQ (management), Redis, Nginx.
- [ ] Init scripts creating `auth_db`, `product_db`, `order_db`, `inventory_db` and one DB user per service.
- [ ] `infrastructure/rabbitmq/definitions.json`: exchange, 6 queues, retry/DLQ arguments.
- [ ] Healthchecks for every infrastructure container.
- [ ] Nginx: routing, block `/internal/`, `X-Correlation-ID`, `worker_connections 4096`, upstream DNS re-resolution.
- [ ] Script that generates the JWT key pair into `secrets/jwt/` (gitignored).
- [ ] `.env.example`.
- [ ] Install golangci-lint v2 and k6; create `make lint` per [coding-standards.md](coding-standards.md#6-running-everything).

**Deliverable:** `docker compose up` starts all infrastructure; the RabbitMQ UI shows every queue.

#### Day 2 — Auth Service (Laravel)

- [ ] Scaffold Laravel per [coding-standards.md §2](coding-standards.md#2-scaffolding-without-losing-config-files); set up Pint and PHPStan/Larastan.
- [ ] Run Laravel on php-fpm/Octane in Docker.
- [ ] `users` migration (with `role`).
- [ ] Register, login, me.
- [ ] Sign RS256 JWTs (`firebase/php-jwt` or `lcobucci/jwt`) with the claims in [architecture.md §8](architecture.md#8-security).
- [ ] Seed 1 admin and 100 demo users; `php artisan load-test:tokens` command (local only).
- [ ] Feature tests.

**Deliverable:** logging in returns a JWT that verifies with the public key.

#### Day 3 — Product Service (Laravel)

- [ ] `categories` and `products` migrations (price as `BIGINT`).
- [ ] Middleware verifying the JWT with the public key; `role = ADMIN` for write endpoints.
- [ ] CRUD, search, pagination, API Resources, validation.
- [ ] `GET /internal/products?ids=`.
- [ ] Demo seed data.
- [ ] Feature tests.

**Deliverable:** full Product API through the gateway; `/internal/` blocked from outside.

#### Day 4 — Order Service foundation (Go)

- [ ] Go module, Gin, layout `cmd/api`, `internal/{handler,service,repository,model,middleware,config}`.
- [ ] pgx pool; migrations for `orders`, `order_items`, `outbox_events`, `processed_events`.
- [ ] `/health`, `/ready`, structured logging (`slog`), correlation ID middleware.
- [ ] RS256 JWT middleware.
- [ ] Product client: batch lookup, 2s total budget including the retry, semaphore, `MaxIdleConnsPerHost`.
- [ ] `POST /api/orders`: idempotency + price snapshot + insert PENDING + outbox in one transaction. Returns `202`.
- [ ] `GET /api/orders`, `GET /api/orders/{id}`.
- [ ] Graceful shutdown of the HTTP server.

**Deliverable:** a `PENDING` order can be created; its `order.created` row sits in the outbox.

#### Day 5 — Inventory Service foundation (Go)

- [ ] Migrations for `stocks` (with `CHECK`), `stock_adjustments`, `inventory_reservations`, `cancelled_orders`, `outbox_events`, `processed_events`.
- [ ] `GET /api/inventory/stocks`, `POST .../adjustments` (admin).
- [ ] `Reserve(ctx, tx, orderID, items)` and `Release(ctx, tx, orderID)` per [architecture.md §6.1](architecture.md#61-reservation-algorithm-inventory-ordercreated-handler).
- [ ] Repository-level concurrency test: 100 goroutines calling `Reserve` on stock = 10 against a real DB (testcontainers or a test DB in compose), build tag `integration`.

**Deliverable:** `Reserve` never oversells, even when called in parallel.

#### Day 6 — RabbitMQ: outbox relay and consumers

- [ ] AMQP package in each service: connect, reconnect, publisher confirms.
- [ ] Outbox relay (Order and Inventory): `FOR UPDATE SKIP LOCKED`, batch of 50, per-row backoff (`next_attempt_at`).
- [ ] Inventory consumer for `order.created` and `order.cancelled`: dedupe, advisory lock, tombstone, outbox write.
- [ ] Order consumer for `inventory.reserved` / `inventory.reservation_failed`: dedupe, `UPDATE ... WHERE status='PENDING'`.
- [ ] Manual ACK, error classification (permanent / transient / dependency down), retry via `x-death`, DLQ, pausing the consumer while the DB is down.

**Deliverable:** a few hundred ms after creation, an order becomes `CONFIRMED` or `REJECTED`.

#### Day 7 — Completing the saga and review

- [ ] `POST /api/orders/{id}/cancel` + `order.cancelled` through the outbox.
- [ ] PENDING timeout job (2 minutes) + `order.cancelled`.
- [ ] Manual testing with Postman/HTTP files: success, insufficient stock, cancel, Product down, Inventory down.
- [ ] Check DB invariants ([database-schema.md §4](database-schema.md#4-inventory-service--postgresql-inventory_db)).
- [ ] Fix bugs; update docs where they drifted.

**Deliverable:** stable backend MVP with create, confirm, reject, and cancel flows.

### Sprint 2 — Frontend, reliability and testing (Day 8–14)

#### Day 8 — React foundation

- [ ] Scaffold Vite + React + TypeScript per [coding-standards.md §2](coding-standards.md#2-scaffolding-without-losing-config-files), install ESLint/Prettier; Tailwind or MUI.
- [ ] Axios instance: attach token, handle `401`, normalize errors from the envelope.
- [ ] TanStack Query, Zustand.
- [ ] Login / Register, auth state, protected routes.

**Deliverable:** logging in works from the UI.

#### Day 9 — Products and cart

- [ ] Product list: search, pagination, stock display (`/api/inventory/stocks`).
- [ ] Product detail.
- [ ] Cart (Zustand, persisted): add, remove, change quantity, total.

**Deliverable:** browsing products and managing the cart.

#### Day 10 — Checkout and orders

- [ ] Checkout: generate one `Idempotency-Key` per checkout attempt (kept on resubmit or retry).
- [ ] Waiting screen: poll `GET /api/orders/{id}` with `refetchInterval`, stop when no longer `PENDING` or after 30s.
- [ ] Show `CONFIRMED` / `REJECTED` with the reason.
- [ ] Order history, order detail, cancel button.
- [ ] Loading and error states.

**Deliverable:** a complete purchase through the UI.

#### Day 11 — Messaging reliability

- [ ] Duplicate messages: republish the same `event_id` → handled once.
- [ ] Out of order: `order.cancelled` before `order.created` → no reservation.
- [ ] Transient errors: make a statement time out → message goes through retry, then succeeds or lands in the DLQ.
- [ ] Stop the Inventory DB for 1 minute → the consumer pauses, the DLQ stays empty, and everything is processed afterwards, cancellations included.
- [ ] Malformed message → DLQ immediately.
- [ ] Restart RabbitMQ mid-run: services reconnect, the outbox catches up.

**Deliverable:** messaging survives duplicates, reordering, and broker restarts.

#### Day 12 — Advanced Go and load

- [ ] Graceful shutdown for consumers and the outbox relay.
- [ ] Context cancellation through HTTP → service → repository.
- [ ] Tune pgx pools, prefetch, Nginx, php-fpm.
- [ ] Redeploy `order-service` and `inventory-service` one at a time under load ([architecture.md §11](architecture.md#11-deploying-one-service)): no lost orders, no lasting `502`.
- [ ] Run the **last item** scenario (section 5.1) and its variants.
- [ ] `docker compose up --scale inventory-service=3 --scale order-service=2` and run again.

**Deliverable:** 1000 concurrent orders, no overselling, consistent data.

#### Day 13 — Integration tests and observability

- [ ] End-to-end integration tests runnable with one command (`make test-integration`).
- [ ] JSON logs with `correlation_id` in every service; trace one order from HTTP to both consumers.
- [ ] README: how to run, how to test, architecture diagram.

**Deliverable:** the system can be debugged and tested.

#### Day 14 — Demo

- [ ] Build images and run everything from a clean machine.
- [ ] Demo: login, purchase, insufficient stock, cancel, service downtime, last item.
- [ ] Finish the docs and record a demo video.

**Deliverable:** a complete, presentable project.

## 4. Topics per day

| Day | Topics |
|---|---|
| 1 | Monolith vs microservices, DDD, bounded contexts, Docker networking |
| 2 | Authentication, JWT, asymmetric signatures (RS256) |
| 3 | RESTful APIs, API contracts, pagination |
| 4 | Go project structure, DI, interfaces, HTTP idempotency |
| 5 | SQL transactions, row locking, isolation levels, advisory locks |
| 6 | AMQP, exchanges/queues/bindings, publisher confirms, Transactional Outbox |
| 7 | Choreographed saga, compensation, state machines |
| 8 | React architecture, server state vs client state |
| 9 | State management, persistence |
| 10 | Async UX, polling, client-side idempotency |
| 11 | At-least-once delivery, retry, DLQ, message ordering |
| 12 | Goroutines, race conditions, context, graceful shutdown, connection pools |
| 13 | Observability, correlation IDs, integration testing |
| 14 | System design, deployment |

## 5. Required test scenarios

### 5.1. Last item: 1000 orders, stock of 1

**Setup**

Every run uses its own `RUN_ID` and its own product, so it can be repeated without cleaning any table:

- `RUN_ID` = timestamp or UUID.
- As admin, `POST /api/products` with SKU `LAST-ITEM-<RUN_ID>`; keep the returned id as `PRODUCT_ID`.
- As admin, adjust its stock by `delta = 1` through the API, giving `available = 1, reserved = 0`.
- Generate `tests/load/tokens.json` with `php artisan load-test:tokens` in `auth-service`: one token for each of the 100 seeded users. Do not log in through the API: bcrypt is slow and login is rate-limited.

**Load** — `tests/load/last-item.js` (k6):

```js
import http from 'k6/http';
import { check } from 'k6';

export const options = {
  scenarios: {
    burst: { executor: 'shared-iterations', vus: 1000, iterations: 1000, maxDuration: '60s' },
  },
};

const tokens = JSON.parse(open('./tokens.json'));
const { RUN_ID, PRODUCT_ID } = __ENV;
if (!RUN_ID || !PRODUCT_ID) throw new Error('RUN_ID and PRODUCT_ID are required');

export default function () {
  const res = http.post(
    'http://localhost/api/orders',
    JSON.stringify({ items: [{ product_id: Number(PRODUCT_ID), quantity: 1 }] }),
    {
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${tokens[__VU % tokens.length]}`,
        'Idempotency-Key': `last-item-${RUN_ID}-${__VU}-${__ITER}`,
      },
    },
  );
  check(res, { 'accepted or overloaded': (r) => r.status === 202 || r.status === 503 });
}
```

Run it with `k6 run -e RUN_ID=... -e PRODUCT_ID=... tests/load/last-item.js`.

**Wait** until all of these hold in two checks 5 seconds apart (RabbitMQ statistics lag a little), with a 120s limit:

- `inventory.order-events`, `order.inventory-events` and both `.retry` queues hold 0 messages (RabbitMQ Management API).
- Neither service has unpublished outbox rows.
- No order for `PRODUCT_ID` is `PENDING`.

**Verify with SQL** — this decides pass/fail, not the HTTP responses:

```sql
-- order_db (:product_id = PRODUCT_ID of this run)
SELECT o.status, o.reject_reason, count(*)
FROM orders o JOIN order_items i ON i.order_id = o.id
WHERE i.product_id = :product_id
GROUP BY 1, 2;
SELECT count(*) FROM outbox_events WHERE published_at IS NULL;

-- inventory_db
SELECT available_quantity, reserved_quantity FROM stocks WHERE product_id = :product_id;
SELECT status, count(*) FROM inventory_reservations WHERE product_id = :product_id GROUP BY 1;
SELECT count(*) FROM outbox_events WHERE published_at IS NULL;
```

**Expected**

| Check | Value |
|---|---|
| `CONFIRMED` orders | exactly 1 |
| Total orders | at least the number of `202` responses (a client may time out after its order was saved) |
| `REJECTED / INSUFFICIENT_STOCK` orders | total orders − 1 |
| `PENDING` orders | 0 |
| `stocks` (available / reserved) | 0 / 1 |
| `RESERVED` reservations | 1 |
| Unpublished outbox rows | 0 in both services |
| DLQ | empty |

`503` responses from overload are acceptable; those requests create no order. The test checks **consistency**, not 1000/1000 successes.

Wrap all of this in `make test-last-item`.

### 5.2. Variants

| Variant | Expected |
|---|---|
| 1000 requests **from one user** with only 10 distinct `Idempotency-Key`s | Exactly 10 orders |
| Restart `inventory-service` mid-run | Same final result as 5.1, just slower |
| Restart RabbitMQ mid-run | Still `202`; the outbox catches up; same final result as 5.1 |
| Stock = 10, 1000 orders of 1–3 units each | Total reserved ≤ 10, `available + reserved = 10`, DB invariants hold |
| `--scale inventory-service=3` | Same result as 5.1 |

### 5.3. Go exercises

| Exercise | Concepts |
|---|---|
| 100 goroutines calling `Reserve` in parallel | Concurrency, row locks |
| Product Service answers after 5 seconds | Context, timeout, `503` |
| Send the same request twice | HTTP idempotency |
| Republish the same `event_id` | Consumer idempotency |
| `order.cancelled` arrives before `order.created` | Message ordering, tombstones |
| DB connection lost while consuming | Pausing the consumer, redelivery |
| `SIGTERM` while handling a message | Graceful shutdown |

## 6. Definition of Done

- [ ] `docker compose up` starts the whole system from a clean machine.
- [ ] Register and log in via Laravel; Product, Order and Inventory verify RS256 JWTs.
- [ ] React shows products and stock; places orders and tracks their status.
- [ ] Order and Inventory communicate only through RabbitMQ; no service touches another service's DB.
- [ ] Outbox in both Go services; consumers use manual ACK, are idempotent, and have retry and DLQ.
- [ ] Cancelling an order returns stock; orders PENDING for more than 2 minutes become `REJECTED`.
- [ ] The last-item scenario (1000 orders, stock of 1) meets every expectation in 5.1.
- [ ] `Idempotency-Key` never creates duplicate orders.
- [ ] A failing dependency produces a proper response within 2s, never a hang.
- [ ] A RabbitMQ restart loses no orders.
- [ ] Unit tests, integration tests, load tests and a README exist.

## 7. Phase 2 — Payment

Starts only after the Definition of Done above is met. Design: [payment-phase.md](payment-phase.md).

- [ ] Payment Service foundation: `payment_db`, migrations, mock provider, gateway route.
- [ ] Order: `payment_method` (`COD` default, `ONLINE`), `AWAITING_PAYMENT`, payment deadline job, `order.awaiting_payment`, `order.confirmed`.
- [ ] Inventory: `COMMITTED` reservations for paid orders.
- [ ] Payments: idempotent creation, signed webhooks, attempts, reconciliation job.
- [ ] Refunds for cancelled and expired orders.
- [ ] Frontend: payment step and deadline on the order page.
- [ ] The COD flow and the last-item scenario (5.1) still pass unchanged.
- [ ] Every scenario in [payment-phase.md §8](payment-phase.md#8-required-tests).

**Deliverable:** a customer is never charged twice, and an online order that is not confirmed never keeps the money.
