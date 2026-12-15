---
paths:
  - "services/*/migrations/**"
  - "services/*/internal/repository/**"
  - "services/*/database/**"
  - "infrastructure/mysql/**"
  - "infrastructure/postgres/**"
---

# Database

Source of truth: `docs/database-schema.md`. For new migrations, use the `/db-migration` skill.

## Ownership

| Database | Engine | Owner | DB user |
|---|---|---|---|
| `auth_db` | MySQL 8 | Auth | `auth_user` |
| `product_db` | MySQL 8 | Product | `product_user` |
| `order_db` | PostgreSQL 16 | Order | `order_user` |
| `inventory_db` | PostgreSQL 16 | Inventory | `inventory_user` |

Each DB user is granted privileges on its own database only (init scripts in `infrastructure/mysql/` and `infrastructure/postgres/`). Never connect a service with another service's user or a superuser.

## Schema rules

- Money `BIGINT`; quantities `INTEGER` with `CHECK (> 0)` or `CHECK (>= 0)`; statuses `VARCHAR` + `CHECK (status IN (...))`.
- Cross-service ids are plain columns, never foreign keys.
- Every unique business rule is a database constraint, not only an application check (`(user_id, idempotency_key)`, `(order_id, product_id)`, `sku`, `email`).
- Indexes for every query path; partial indexes for hot status filters.

## Repository code (pgx)

- Plain SQL in Go string constants next to the method that uses them; positional parameters (`$1`), never string concatenation.
- Methods that write take `pgx.Tx` (or a small `DBTX` interface satisfied by both `pgxpool.Pool` and `pgx.Tx`).
- Always check `CommandTag.RowsAffected()` on conditional updates and turn 0 into a meaningful domain result.
- Map constraint violations by SQLSTATE (`23505` unique, `23514` check) via `pgconn.PgError` into domain errors.
- `rows.Close()` deferred and `rows.Err()` checked (lint enforces); prefer `pgx.CollectRows` with `pgx.RowToStructByName`.
- Use `SELECT ... FOR UPDATE SKIP LOCKED` only for work queues (outbox, expiry). For stock, reserve with a conditional `UPDATE`; releasing first locks rows with `ORDER BY product_id FOR UPDATE`.
- Pool: `max_conns` 20–30 per service; total across replicas must stay below Postgres `max_connections`.
