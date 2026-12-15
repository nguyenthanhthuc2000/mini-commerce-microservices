---
paths:
  - "services/order-service/**"
  - "services/inventory-service/**"
---

# Go services (shared)

Applies to Order and Inventory. Service-specific rules: `order-service.md`, `inventory-service.md`.

## Layout

```
cmd/api/main.go          # config, wiring, start/stop; no business logic
internal/config/         # env → typed struct, validated at startup
internal/handler/        # Gin handlers: bind, validate, call service, map errors → HTTP
internal/consumer/       # AMQP consumers: parse envelope, call service, ack/retry/DLQ
internal/outbox/         # outbox relay
internal/messaging/      # AMQP connection/reconnect, publisher, envelope, error classification
internal/service/        # business logic, owns transactions
internal/repository/     # plain SQL with pgx; no business decisions
internal/model/          # domain types, status enums, domain errors
internal/middleware/     # JWT, correlation ID, request logging, recovery
migrations/              # golang-migrate SQL files
```

Dependencies point inward: handler/consumer → service → repository → pgx. `model` depends on nothing. No package imports `handler` or `consumer`.

## Rules

- **Transactions live in `service`.** The service begins the transaction and passes `pgx.Tx` to repository methods. Repositories never begin or commit transactions themselves.
- Helper: `func (s *Service) withTx(ctx context.Context, fn func(pgx.Tx) error) error` with `defer tx.Rollback(ctx)` and a single commit.
- **Interfaces are declared where they are used** (in `service` for repositories, in `handler` for services), and kept small. Wire concrete types in `main.go`; no DI framework.
- **Context:** every exported function doing I/O takes `ctx context.Context` first. Never store a context in a struct. Never use `context.Background()` outside `main` and tests.
- **Errors:** domain errors in `model` (`ErrOrderNotFound`, `ErrNotCancellable`, …). Wrap with `fmt.Errorf("...: %w", err)`. The handler maps domain errors to the codes in `docs/api-contracts.md` in one place (`handler/errors.go`). Never return raw DB errors to clients.
- **Money:** `int64`. **IDs:** `uuid.UUID` (v7) via `github.com/google/uuid`.
- **Enums:** typed string constants (`type OrderStatus string`) with an exhaustive `switch`; never compare against bare string literals outside `model`.
- **Logging:** `slog` JSON handler, logger from context (`log := logger.From(ctx)`), keys snake_case, always `correlation_id` (the middleware applies the same format check as Nginx, since debug ports bypass the gateway); add `order_id` whenever known. Never log tokens or request bodies containing credentials.
- **Config:** all from env, validated at startup; fail fast with a clear message. No defaults for secrets.
- **HTTP server:** `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout` set explicitly. Gin in release mode outside tests.
- **Graceful shutdown order:** stop accepting HTTP → cancel AMQP consumers and wait for in-flight messages → stop outbox relay after its current batch → close AMQP connection → close DB pool. Bound the whole sequence with a timeout (e.g. 20s).
- **Health:** `/health` never touches dependencies; `/ready` pings the DB and checks the AMQP connection is open and consumers are subscribed.

## Libraries

Gin, `github.com/jackc/pgx/v5` (+ `pgxpool`), `github.com/rabbitmq/amqp091-go`, `github.com/golang-jwt/jwt/v5`, `github.com/google/uuid`, `github.com/golang-migrate/migrate/v4`, `github.com/testcontainers/testcontainers-go` and `github.com/stretchr/testify` for tests. Adding any other dependency needs a reason in the change description.
