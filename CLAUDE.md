# CLAUDE.md

Mini Commerce: a microservices learning project. Order and Inventory talk to each other **only through RabbitMQ** (choreographed saga + Transactional Outbox). Learning outcomes matter more than speed: prefer code that is clear, correct, and backed by tests that prove it.

## Read before working

| When working on | Read |
|---|---|
| Order flow, saga, outbox, locking | `docs/architecture.md` |
| Tables, migrations, SQL | `docs/database-schema.md` |
| Endpoints, error codes, headers | `docs/api-contracts.md` |
| Events, queues, retry, DLQ | `docs/event-contracts.md` |
| Lint, formatting, scaffolding | `docs/coding-standards.md` |
| Current step, scope | `docs/roadmap.md` |
| Payment (Phase 2, planned; do not implement before it starts) | `docs/payment-phase.md` |

The docs are the contract. Changing an API, event, schema or flow means **updating the docs in the same change**. If code and docs disagree and it is unclear which is right, ask instead of picking one.

## Invariants that must not break

- A service never reads or writes another service's database; no cross-service foreign keys.
- Order ↔ Inventory: no REST calls between them. Order → Product: only `GET /internal/products?ids=`.
- Business data and its event are written **in the same transaction** (outbox). Never publish directly from a handler.
- Consumers: manual ACK after commit; dedupe via `processed_events` in the same transaction; never `nack(requeue=true)`.
- Order status changes are always `UPDATE ... WHERE status = <source>`; 0 rows = stale event → ACK and ignore.
- Inventory: advisory lock on `order_id` at the start of the `order.created`/`order.cancelled` handlers; reserve in ascending `product_id` order; keep `CHECK (available_quantity >= 0)`.
- Money is an integer (VND): `BIGINT` / `int64` / `int`. Never float.
- Never trust prices from the client. Never store tokens in `localStorage`.
- Every call leaving the process has a context and a timeout.
- `/internal/*` is never exposed through Nginx.

## Commands

```bash
# Go (in services/order-service or services/inventory-service)
golangci-lint run ./... && go test -race -tags=integration ./...   # needs Docker (testcontainers)

# Laravel (in services/auth-service or services/product-service)
composer lint && php artisan test

# Frontend (in frontend/web-app)
npm run lint && npm run typecheck && npm run format:check && npm test

# Whole system
docker compose up -d
make test-integration
make test-last-item
```

Run lint + tests for every stack you touched before reporting done. Report real results, including failures.

## Component rules

Detailed rules per architectural component live in `.claude/rules/` and load automatically when you work on matching paths:

| Rule file | Applies to |
|---|---|
| `go-services.md` | Order + Inventory: layout, transactions, errors, logging, shutdown |
| `order-service.md` | Order creation, idempotency, status transitions, workers |
| `inventory-service.md` | Reservation algorithm, release, adjustments, required tests |
| `laravel-services.md` | Auth + Product: structure, validation, envelope, JWT verification |
| `auth-service.md` | Passwords, token issuing, rate limiting |
| `product-service.md` | Catalog rules, `/internal/products` |
| `frontend.md` | Structure, state, HTTP client, checkout and polling |
| `messaging.md` | Topology, connections, outbox relay, consumers |
| `database.md` | Ownership, schema rules, pgx repository code |
| `gateway.md` | Nginx routing, `/internal` blocking, correlation ID |
| `infrastructure.md` | Docker Compose, images, env, Makefile |
| `testing.md` | Test levels, real dependencies, concurrency tests |

## Language

Everything in the repository is written in English: docs, code, comments, commit messages, and log messages.

## Project skills

- `/add-event`: add or change a RabbitMQ event end to end.
- `/db-migration`: write a migration following the conventions.
- `/verify-consistency`: run the last-item test and check DB invariants.
- `/review-architecture`: review a change against `REVIEW.md`.
