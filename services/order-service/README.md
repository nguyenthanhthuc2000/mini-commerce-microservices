# Order Service

Accepts orders, snapshots prices from Product Service, and tracks order status.
Rules: `.claude/rules/order-service.md`. API: `docs/api-contracts.md` §5.

| Variable | Required | Default | Meaning |
|---|---|---|---|
| `ORDER_DB_DSN` | yes | | `postgres://order_user:...@postgres:5432/order_db` |
| `PRODUCT_SERVICE_URL` | yes | | `http://product-service:8000` |
| `RABBITMQ_URL` | yes | | `amqp://user:password@rabbitmq:5672/` |
| `JWT_PUBLIC_KEY_PATH` | yes | | Public key used to verify tokens |
| `HTTP_PORT` | no | 8000 | |
| `ORDER_DB_MAX_CONNS` | no | 20 | Pool size per replica |

```bash
go run ./cmd/migrate up                  # apply migrations (or: down)
go run ./cmd/api
go test -race ./...                      # unit tests
go test -race -tags=integration ./...    # everything, needs Docker
```

The image contains both `/app/api` and `/app/migrate`. Stopping takes up to 20 seconds, so run it with `stop_grace_period: 30s`.

`internal/jobs`, `internal/outbox`, `internal/testmq` and `internal/messaging` (except `events.go`) are the same in Order and Inventory: change both together.
`/ready` fails while RabbitMQ is down or the consumer is paused; HTTP requests are still served.
