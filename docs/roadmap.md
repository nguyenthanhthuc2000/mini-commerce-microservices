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

## 3. Step-by-step plan

How to use it:

- Do the steps in order; each one builds on the previous ones. Step `4.3` is the third step of Day 4.
- Tick a step only when its **Done when** check has actually been run and passes.
- Aim for one commit per step. Lint and the tests of the stack you touched must pass.
- If a day overflows, carry the steps over. Do not skip a check to keep the schedule.

### Sprint 1 — Backend and event flow (Day 1–8)

#### Day 1 — Infrastructure

- [x] **1.1 Compose skeleton.** `docker-compose.yml` with MySQL 8, PostgreSQL 16, RabbitMQ (management) and Redis; pinned versions, named volumes, healthchecks; `.env.example`.
  **Done when:** `docker compose up -d` shows every container healthy.
- [x] **1.2 Databases.** Init scripts for the four databases with one user each; set PostgreSQL `max_connections` high enough for the pools of every replica.
  **Done when:** `order_user` can connect to `order_db` and is refused on `inventory_db`; same check for MySQL.
- [x] **1.3 RabbitMQ topology.** `definitions.json` with the vhost, users, permissions, the exchange, 6 queues, bindings and retry/DLQ arguments.
  **Done when:** after `docker compose down -v` and `up`, you can log in to the RabbitMQ UI and see every queue.
- [x] **1.4 JWT keys.** `infrastructure/scripts/generate-jwt-keys.sh` writes the key pair to `secrets/jwt/`.
  **Done when:** both files exist and `git status` does not list them.
- [x] **1.5 Gateway.** Nginx ≥ 1.27.3: routing, `/internal/` blocked, `X-Correlation-ID`, upstream DNS re-resolution, JSON error pages.
  **Done when:** `/internal/products` returns `404`; a path whose upstream is down returns the JSON `SERVICE_UNAVAILABLE` error; an invalid `X-Correlation-ID` is replaced.
- [x] **1.6 Tooling.** Install golangci-lint v2 (k6 runs in Docker); `Makefile` with `up`, `down`, `logs`, `lint`, `test`. Decide how the debug ports of Order and Inventory work with `--scale` (for example, publish them only in an override file) and update the README.
  **Done when:** every target runs, skipping services that do not exist yet.

**Deliverable:** one command starts all infrastructure from a clean state.

#### Day 2 — Auth Service (Laravel)

- [x] **2.1 Scaffold.** Laravel per [coding-standards.md §2](coding-standards.md#2-scaffolding-without-losing-config-files), Pint, PHPStan, Dockerfile with php-fpm/Octane, added to compose.
  **Done when:** `composer lint` passes and `/health` answers inside the Docker network.
- [x] **2.2 Error envelope and correlation ID.** One exception renderer, correlation ID middleware, JSON logs.
  **Done when:** tests show that 400, 401, 404 and 500 all use the envelope.
- [x] **2.3 Users and registration.** Migration, model, `POST /api/auth/register`.
  **Done when:** tests cover success, `EMAIL_TAKEN`, and a client-sent `role` being ignored.
- [x] **2.4 Login and JWT.** RS256 signing with the claims in [architecture.md §8](architecture.md#8-security).
  **Done when:** the token verifies with the public key; unknown email and wrong password return the same response.
- [x] **2.5 Current user.** JWT middleware and `GET /api/auth/me`. Auth needs the public key too: mount it and update the infrastructure rule.
  **Done when:** expired, tampered and wrong-audience tokens all return `401`.
- [x] **2.6 Rate limiting.** Login and register, per IP and per email; trust the proxy so the client IP is used, not Nginx's. Add `429` and its error code to `api-contracts.md`.
  **Done when:** a test hits the limit and gets the `429` envelope.
- [x] **2.7 Seed data.** 1 admin, 100 users, `php artisan load-test:tokens`.
  **Done when:** the command writes 100 valid tokens.

**Deliverable:** logging in through the gateway returns a JWT that verifies with the public key.

#### Day 3 — Product Service (Laravel)

- [x] **3.1 Scaffold.** As 2.1 and 2.2, plus JWT middleware and `role:ADMIN`.
  **Done when:** a `USER` token gets `403` on an admin route.
- [x] **3.2 Schema and seed.** `categories`, `products` (price as `BIGINT`), demo data.
  **Done when:** migrations run up → down → up.
- [x] **3.3 Public reads.** Product list (search, category, pagination), detail, categories.
  **Done when:** tests show the documented `meta` shape and that `INACTIVE` products are hidden.
- [x] **3.4 Admin writes.** Create, update, set `INACTIVE`.
  **Done when:** tests cover validation, `401`, `403`, and `sku` being immutable.
- [x] **3.5 Internal lookup.** `GET /internal/products?ids=`.
  **Done when:** it returns `INACTIVE` products, omits unknown ids, uses one query, and is `404` through the gateway.

**Deliverable:** full Product API through the gateway.

#### Day 4 — Order Service foundation (Go)

- [x] **4.1 Skeleton.** Module, layout, config, `slog`, pgx pool, `/health`, `/ready`, HTTP graceful shutdown, Dockerfile, compose with `stop_grace_period`.
  **Done when:** `/ready` fails while PostgreSQL is stopped and recovers afterwards.
- [x] **4.2 Middleware.** Correlation ID, request logging, recovery, RS256 JWT, error mapping.
  **Done when:** a token from Auth is accepted and a tampered one gets `401`.
- [x] **4.3 Migrations.** `orders`, `order_items`, `outbox_events`, `processed_events`.
  **Done when:** up → down → up works.
- [x] **4.4 Product client.** Batch lookup with a 2s total budget, semaphore, at most 1 retry.
  **Done when:** against a fake server that answers after 5s, the client fails within about 2s.
- [x] **4.5 Create order.** Order, items and outbox row in one transaction.
  **Done when:** integration tests show prices come from Product, and a failure midway leaves no rows.
- [x] **4.6 Idempotency.** Lookup and lost insert race, both comparing `request_hash`.
  **Done when:** 50 concurrent requests with one key create one order; a different body gets `422`.
- [x] **4.7 Read orders.** List and detail.
  **Done when:** another user's order returns `404`.

**Deliverable:** a `PENDING` order can be created and its `order.created` row sits in the outbox.

#### Day 5 — Inventory Service foundation (Go)

- [x] **5.1 Skeleton and migrations.** As 4.1 to 4.3, with `stocks`, `stock_adjustments`, `inventory_reservations`, `cancelled_orders`, and the shared tables.
  **Done when:** up → down → up works.
- [x] **5.2 Stock API.** Read stock; admin adjustments with history.
  **Done when:** tests cover a valid negative `delta`, a result below zero (`409`, no history row), and the adjustments invariant.
- [x] **5.3 Reserve.** Per [architecture.md §6.1](architecture.md#61-reservation-algorithm-inventory-ordercreated-handler).
  **Done when:** 100 goroutines on stock 10 give exactly 10 successes, and a failing second item reserves nothing.
- [x] **5.4 Release.** Lock rows in `product_id` order, then release.
  **Done when:** concurrent reserves and releases over shared products cause no deadlock, and both invariants return 0 rows.

**Deliverable:** stock is never oversold, even when called in parallel.

#### Day 6 — Messaging, part 1: from outbox to Inventory

- [x] **6.1 Contract samples.** One sample file per event in `contracts/events/`, shared by publisher and consumer tests.
  **Done when:** there is a sample for all four events and each service's structs parse it.
- [x] **6.2 AMQP connection.** Connect, reconnect with backoff, publisher confirms, passive topology check.
  **Done when:** after a RabbitMQ restart the service reconnects by itself and `/ready` recovers.
- [x] **6.3 Outbox relay.** Batches, confirms, per-row backoff, in both services.
  **Done when:** 50 unroutable rows do not block a valid one, and two relays together handle each row without conflicts.
- [x] **6.4 Inventory consumer: `order.created`.** Dedupe, advisory lock, tombstone check, reserve, reply event, manual ACK.
  **Done when:** the same `event_id` sent twice reserves once.
- [x] **6.5 Inventory consumer: `order.cancelled`.** Tombstone and release.
  **Done when:** cancelled-before-created reserves nothing, and both handled in parallel end at the initial stock.

**Deliverable:** creating an order through the API makes Inventory reserve stock.

#### Day 7 — Messaging, part 2: reply and error handling

- [x] **7.1 Order consumer.** `inventory.reserved` and `inventory.reservation_failed`, conditional updates.
  **Done when:** a late `inventory.reserved` does not change a `CANCELLED` order.
- [x] **7.2 Retry and DLQ.** Error classification, `x-death` count, DLQ publishing.
  **Done when:** a transient error succeeds on retry, a lasting one reaches the DLQ after 3 retries, and bad JSON goes there immediately.
- [x] **7.3 Pause while the DB is down.**
  **Done when:** with the Inventory DB stopped for 1 minute, the DLQ stays empty and every message is handled afterwards.
- [x] **7.4 Graceful shutdown.** Consumers and relay stop in the documented order.
  **Done when:** `SIGTERM` during handling finishes the message and exits within 20s.

**Deliverable:** shortly after creation, an order becomes `CONFIRMED` or `REJECTED`.

#### Day 8 — Completing the saga

- [x] **8.1 Cancel an order.** Endpoint and `order.cancelled` in one transaction.
  **Done when:** cancelling a `CONFIRMED` order returns its stock, and cancelling twice returns `200`.
- [x] **8.2 PENDING timeout.** Job every 30s, plus `order.cancelled`.
  **Done when:** with Inventory stopped, the order becomes `REJECTED (TIMEOUT)`; after Inventory starts, no stock stays reserved.
- [x] **8.3 Cleanup job.** Outbox and `processed_events` older than 7 days, both services.
  **Done when:** a test shows unpublished rows are never deleted.
- [x] **8.4 Manual walkthrough.** HTTP file (`tests/manual/walkthrough.http`) covering success, insufficient stock, cancel, Product down, Inventory down.
  **Done when:** each result matches [architecture.md §10](architecture.md#10-failure-scenarios) and the invariants hold.
- [ ] **8.5 CI.** Lint and tests as a separate job per service, Go with `-race -tags=integration`. The workflow is written but has never run: GitHub Actions is locked for this account, so run `make lint test` locally.
  **Done when:** a push runs the jobs, and a deliberately broken event field makes one fail.

**Deliverable:** stable backend MVP with create, confirm, reject and cancel.

### Sprint 2 — Frontend, reliability and demo (Day 9–14)

#### Day 9 — Frontend: login, products, cart

Keep the styling simple; the learning goals are in the backend.

- [x] **9.1 Scaffold.** Vite + React + TypeScript per [coding-standards.md §2](coding-standards.md#2-scaffolding-without-losing-config-files), ESLint, Prettier, Vitest with a `test` script, TanStack Query, Zustand.
  **Done when:** lint, typecheck, format check and tests all pass.
- [x] **9.2 HTTP client and auth.** Axios instance, error envelope, login, register, protected routes. A `401` from the login request itself shows an error instead of redirecting.
  **Done when:** login works through the gateway and a wrong password shows a message.
- [x] **9.3 Products.** List with search, pagination and stock; detail page.
  **Done when:** loading, error and empty states all render.
- [x] **9.4 Cart.** Add, remove, change quantity, total; persisted.
  **Done when:** cart tests pass and the cart survives a reload.

**Deliverable:** a logged-in user can fill a cart.

#### Day 10 — Frontend: checkout and orders

- [x] **10.1 Checkout.** One `Idempotency-Key` per checkout attempt, kept on retry.
  **Done when:** a double click creates one order.
- [x] **10.2 Waiting screen.** Poll every second, stop on a final status or after 30s.
  **Done when:** tests cover `CONFIRMED`, `REJECTED` with its reason, and the 30s stop.
- [x] **10.3 Orders.** History, detail, cancel button.
  **Done when:** cancelling updates the page and `REJECTED` orders offer no cancel button.

**Deliverable:** a complete cash-on-delivery purchase through the UI.

#### Day 11 — Failure tests on the full stack

Days 6–8 tested each mechanism alone. These steps test the running system.

- [x] **11.1 End-to-end suite.** `make test-integration`: success, insufficient stock, cancel, duplicate request.
  **Done when:** it passes twice in a row without cleaning the databases.
- [x] **11.2 Duplicates and ordering.** Republish an event; deliver `order.cancelled` first.
  **Done when:** stock and order status stay correct.
- [x] **11.3 RabbitMQ restart** while orders are being created.
  **Done when:** requests still return `202` and no order stays `PENDING`.
- [x] **11.4 Service outages.** Stop Product, then Inventory, then each database.
  **Done when:** each behaves as in [architecture.md §10](architecture.md#10-failure-scenarios).

**Deliverable:** messaging survives duplicates, reordering and restarts.

#### Day 12 — Load, scaling, deployment

- [x] **12.1 Last item.** Script and `make test-last-item` (section 5.1).
  **Done when:** every expectation in 5.1 is met, twice in a row.
- [x] **12.2 Tuning.** Connection pools, prefetch, Nginx, php-fpm; record the numbers before and after.
  **Done when:** each change is backed by a measurement.
- [x] **12.3 Scaling.** `docker compose up -d --scale inventory-service=3 --scale order-service=2`.
  **Done when:** 12.1 gives the same result.
- [x] **12.4 Variants.** Section 5.2.
  **Done when:** every row of the table passes.
- [x] **12.5 Deploy under load.** Redeploy `order-service`, then `inventory-service` ([architecture.md §11](architecture.md#11-deploying-one-service)).
  **Done when:** no order is lost and there are no lasting `502` responses.

**Deliverable:** 1000 concurrent orders, no overselling, consistent data.

#### Day 13 — Observability and documentation

- [x] **13.1 Trace one order.** `correlation_id` in the logs of every service.
  **Done when:** one `grep` shows the path from HTTP through both consumers.
- [x] **13.2 See the backlog.** A `make status` target printing queue sizes, DLQ sizes and unpublished outbox rows.
  **Done when:** it shows messages piling up while Inventory is stopped.
- [x] **13.3 README.** How to run, test and debug.
  **Done when:** every command in it has been run as written.
- [x] **13.4 Admin screens.** Products (create, edit, stop selling, stock) and orders of every customer, read-only.
  **Done when:** a customer's token gets `403` on every admin endpoint.
- [x] **13.5 Catch up** on unfinished steps. Only if none are left: Redis cache or circuit breaker. Only CI (8.5) is left; neither extra was added then.
  **Added later:** the Redis cache for the public product list (2026-12-17).

**Deliverable:** the system can be debugged and tested by someone else.

#### Day 14 — Demo

- [x] **14.1 Clean run.** Fresh clone, `docker compose down -v`, build, start.
  **Done when:** the README alone is enough to get it running.
  **Done:** 2026-12-16, from a fresh clone, images built without cache, next to another running stack (own `COMPOSE_PROJECT_NAME` and ports in `.env`).
- [x] **14.2 Definition of Done.** Go through section 6 and `REVIEW.md`.
  **Done when:** every item is ticked, or listed as a known gap.
- [x] **14.3 Demo and video.** Purchase, insufficient stock, cancel, service outage, last item.

**Deliverable:** a complete, presentable project.

## 4. Topics per day

| Day | Topics |
|---|---|
| 1 | Monolith vs microservices, DDD, bounded contexts, Docker networking |
| 2 | Authentication, JWT, asymmetric signatures (RS256) |
| 3 | RESTful APIs, API contracts, pagination |
| 4 | Go project structure, DI, interfaces, context, HTTP idempotency |
| 5 | SQL transactions, row locking, isolation levels, advisory locks, race conditions |
| 6 | AMQP, exchanges/queues/bindings, publisher confirms, Transactional Outbox, contract tests |
| 7 | At-least-once delivery, retry, DLQ, graceful shutdown |
| 8 | Choreographed saga, compensation, state machines, CI |
| 9 | React architecture, server state vs client state, persistence |
| 10 | Async UX, polling, client-side idempotency |
| 11 | Failure testing, message ordering, eventual consistency |
| 12 | Load testing, connection pools, horizontal scaling, independent deployment |
| 13 | Observability, correlation IDs |
| 14 | System design, deployment |

## 5. Required test scenarios

### 5.1. Last item: 1000 orders, stock of 1

**Setup**

Every run uses its own `RUN_ID` and its own product, so it can be repeated without cleaning any table:

- `RUN_ID` = timestamp or UUID.
- As admin, `POST /api/products` with SKU `LAST-ITEM-<RUN_ID>`; keep the returned id as `PRODUCT_ID`.
- As admin, adjust its stock by `delta = 1` through the API, giving `available = 1, reserved = 0`.
- Generate `tests/load/tokens.json` with `php artisan load-test:tokens` in `auth-service`: one token for each of the 100 seeded users. Do not log in through the API: bcrypt is slow and login is rate-limited.

**Load** — `tests/load/orders.js` (k6, run from the `grafana/k6` image inside the Compose network): 1000 virtual users send one order each, with their own `Idempotency-Key`. Only `202` and `503` are accepted answers.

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

`make test-last-item` does all of this (`tests/integration/load_test.go`).

### 5.2. Variants

| Variant | Expected |
|---|---|
| 1000 requests **from one user** with only 10 distinct `Idempotency-Key`s | Exactly 10 orders |
| Restart `inventory-service` mid-run | Same final result as 5.1, just slower |
| Restart RabbitMQ mid-run | Still `202`; the outbox catches up; same final result as 5.1 |
| Stock = 10, 1000 orders of 1–3 units each | Total reserved ≤ 10, `available + reserved = 10`, DB invariants hold |
| `--scale inventory-service=3` | Same result as 5.1 |

`make test-load` runs 5.1, every variant, and a deployment of both Go services under load. The restart variants send 3000 orders from 200 users, so that the restart happens during the run.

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

### 5.4. Tuning measurements

10,000 orders of 1 unit from 200 parallel users, three runs per setting, everything on one 8-CPU Docker host (2026-12-16). Backlog = time from the last response until no order is `PENDING`.

| Setting | Accepted orders/s | p95 | Backlog |
|---|---|---|---|
| Baseline: pool 20, prefetch 10, php-fpm 20 children | 1110–1190 | 205–227 ms | 8.4–8.6 s |
| Order pool 40 | 1050–1160 | 215–251 ms | 6.5–6.7 s |
| php-fpm 40 children | 1150–1220 | 209–218 ms | 7.1–7.7 s |
| php-fpm static, 20 children | 1090–1110 | 215–228 ms | 6.2–6.6 s |
| Baseline again, before and after prefetch 20 | 1090–1180 | 211–227 ms | 7.1–7.9 s |
| Prefetch 20 (two rounds) | 1020–1110 | 227–262 ms | 8.6–11.0 s |

No setting was changed. None accepts orders faster. The backlog of the baseline itself moves between 7.1 and 8.6 s, so the gains of the pool and php-fpm settings, measured in one round each, are not proven. Prefetch 20 was slower in both rounds. Nginx was not varied.

## 6. Definition of Done

- [x] `docker compose up` starts the whole system from a clean machine.
- [x] Register and log in via Laravel; Product, Order and Inventory verify RS256 JWTs.
- [x] React shows products and stock; places orders and tracks their status.
- [x] Order and Inventory communicate only through RabbitMQ; no service touches another service's DB.
- [x] Outbox in both Go services; consumers use manual ACK, are idempotent, and have retry and DLQ.
- [x] Cancelling an order returns stock; orders PENDING for more than 2 minutes become `REJECTED`.
- [x] The last-item scenario (1000 orders, stock of 1) meets every expectation in 5.1.
- [x] `Idempotency-Key` never creates duplicate orders.
- [x] A failing dependency produces a proper response within 2s, never a hang.
- [x] A RabbitMQ restart loses no orders.
- [x] The last-item result is the same with 3 Inventory and 2 Order replicas.
- [x] One `correlation_id` traces an order from HTTP through both consumers.
- [ ] CI runs lint and tests per service, event contract tests included.
- [x] Unit tests, integration tests, load tests and a README exist.

Checked on 2026-12-16 on the fresh clone of step 14.1: `make lint`, `make test`, `make test-integration` and `make test-load` all passed, and `REVIEW.md` was gone through.

**Known gaps:**

- CI has never run (step 8.5). The same checks pass locally.
- The cleanup job scans its tables without an index, on purpose ([database-schema.md](database-schema.md)).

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
