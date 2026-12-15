---
paths:
  - "services/inventory-service/**"
---

# Inventory Service

Owns: `stocks`, `stock_adjustments`, `inventory_reservations`, `cancelled_orders`, `outbox_events`, `processed_events` in `inventory_db`. Contracts: `docs/api-contracts.md` §6, `docs/event-contracts.md`, algorithm in `docs/architecture.md` §6.1.

This is the service where overselling would happen. Treat every change here as high risk.

## Responsibilities

- Hold stock levels; reserve and release stock in response to events.
- Consume `order.created`, `order.cancelled`. Publish `inventory.reserved`, `inventory.reservation_failed`.
- Never call Order or Product. Never expose reserve/release over HTTP.

## Reserving (`order.created`)

Follow `docs/architecture.md` §6.1 exactly:

1. `processed_events` dedupe insert → 0 rows = already handled.
2. `pg_advisory_xact_lock(hashtext(order_id::text))`.
3. Tombstone check in `cancelled_orders` → skip without reply.
4. `SAVEPOINT`; for each item **sorted by `product_id` ascending**: conditional `UPDATE stocks ... WHERE available_quantity >= q`; check `RowsAffected`; insert reservation row.
5. Any item fails → `ROLLBACK TO SAVEPOINT`, outbox `inventory.reservation_failed` (first failing `product_id`; `PRODUCT_NOT_FOUND` if no stock row exists, else `INSUFFICIENT_STOCK`).
6. All succeed → outbox `inventory.reserved`.
7. Commit, then ACK.

Forbidden:

- `SELECT available_quantity` then `UPDATE` (check-then-act race).
- `SELECT ... FOR UPDATE` per item in request order (deadlocks); if row locks are ever needed, lock in `product_id` order.
- Raising the isolation level as a "fix" instead of the conditional update.
- Removing or relaxing `chk_stock_non_negative`.
- Reserving part of an order.

## Releasing (`order.cancelled`)

Same transaction shape: dedupe → advisory lock → `INSERT INTO cancelled_orders ... ON CONFLICT DO NOTHING` → lock the order's `stocks` rows `ORDER BY product_id FOR UPDATE` → release CTE (both in `docs/database-schema.md` §4 "Releasing") → commit → ACK. No reply event. Releasing an order with no reservations is a no-op, not an error.

## Stock adjustments (admin)

- `delta` only, never absolute values. Use the SQL in `docs/database-schema.md` §4 "Adjusting stock" (ensure the row exists, then conditional `UPDATE`); a one-statement upsert rejects every negative `delta`.
- Conditional `UPDATE` affects 0 rows → roll back, `409 STOCK_WOULD_BE_NEGATIVE`.
- Insert the `stock_adjustments` row in the same transaction. That table is append-only: never `UPDATE` or `DELETE`.
- Never touch `reserved_quantity` from the adjustment endpoint.

## Required tests

- Adjustments: negative `delta` within stock succeeds; below zero → `409` and no `stock_adjustments` row; the ledger invariant returns 0 rows.
- Repository: 100 goroutines × `Reserve` on stock = 10 → exactly 10 succeed, `available = 0`, invariant query returns 0 rows.
- Concurrent reserves and releases of different orders sharing several products → no deadlock (SQLSTATE `40P01`), invariants hold.
- Multi-item reservation where the second item fails → nothing reserved.
- Duplicate `event_id` → handled once.
- `order.cancelled` before `order.created` → no reservation.
- `order.created` and `order.cancelled` for the same order concurrently → stock ends back at its initial value.
