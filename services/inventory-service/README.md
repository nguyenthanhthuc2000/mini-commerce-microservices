# Inventory Service

Holds stock and reserves or releases it for orders. Reserving happens through events only, never over HTTP.
Rules: `.claude/rules/inventory-service.md`. API: `docs/api-contracts.md` §6.

| Variable | Required | Default | Meaning |
|---|---|---|---|
| `INVENTORY_DB_DSN` | yes | | `postgres://inventory_user:...@postgres:5432/inventory_db` |
| `RABBITMQ_URL` | yes | | `amqp://user:password@rabbitmq:5672/` |
| `JWT_PUBLIC_KEY_PATH` | yes | | Public key used to verify tokens |
| `HTTP_PORT` | no | 8000 | |
| `INVENTORY_DB_MAX_CONNS` | no | 20 | Pool size per replica |

```bash
go run ./cmd/migrate up                  # apply migrations (or: down)
go run ./cmd/api
go test -race ./...                      # unit tests
go test -race -tags=integration ./...    # everything, needs Docker
```

The image contains both `/app/api` and `/app/migrate`. Stopping takes up to 20 seconds, so run it with `stop_grace_period: 30s`.

`internal/jobs`, `internal/outbox`, `internal/testmq` and `internal/messaging` (except `events.go`) are the same in Order and Inventory: change both together.
`/ready` fails while RabbitMQ is down or the consumer is paused; HTTP requests are still served.
