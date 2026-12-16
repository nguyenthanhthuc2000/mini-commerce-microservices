---
paths:
  - "services/order-service/**"
---

# Order Service

Owns: `orders`, `order_items`, `outbox_events`, `processed_events` in `order_db`. Contracts: `docs/api-contracts.md` §5, `docs/event-contracts.md`.

## Responsibilities

- Accept orders (`202`), snapshot prices from Product, track order status.
- Publish `order.created`, `order.cancelled`. Consume `inventory.reserved`, `inventory.reservation_failed`.
- Every order is cash on delivery: `inventory.reserved` → `CONFIRMED` directly. Do not add payment fields or statuses before Phase 2 (`docs/payment-phase.md`).
- Never decide stock availability. Never call Inventory over HTTP.

## Creating an order (`POST /api/orders`)

1. Validate the body (1–20 items, quantity 1–100, no duplicate `product_id`) and `Idempotency-Key` (8–100 chars).
2. Compute `request_hash` = sha256 of the normalized body (items sorted by `product_id`).
3. Look up `(user_id, idempotency_key)`. Found → same hash: return it with `202`; different hash: `422 IDEMPOTENCY_KEY_REUSED`. Do this **before** calling Product.
4. Call `GET /internal/products?ids=` (one 2s budget for semaphore wait, attempts and backoff; at most 1 retry, never after a timeout). Missing id → `422 PRODUCT_NOT_FOUND`; `INACTIVE` → `422 PRODUCT_INACTIVE`; timeout/5xx → `503 PRODUCT_SERVICE_UNAVAILABLE`.
5. One transaction: insert order (`PENDING`, `order_code` from `order_code_seq`) with `ON CONFLICT (user_id, idempotency_key) DO NOTHING`; if 0 rows, roll back, read the existing order (concurrent duplicate) and compare `request_hash` as in step 3: same → `202`, different → `422`. Insert items and the `order.created` outbox row.
6. Return `202` with `Location`.

Prices and names always come from step 4, never from the request.

## Status transitions

Only through repository methods that take the expected source status:

| Method | SQL guard |
|---|---|
| `Confirm` | `WHERE id = $1 AND status = 'PENDING'` |
| `Reject(reason)` | `WHERE id = $1 AND status = 'PENDING'` |
| `Cancel` | `WHERE id = $1 AND user_id = $2 AND status IN ('PENDING','CONFIRMED')` + outbox `order.cancelled` in the same TX |
| `ExpirePending` | `WHERE status = 'PENDING' AND created_at < now() - interval '2 minutes'` + outbox `order.cancelled` per order, same TX |

0 rows affected is not an error for consumers (stale event → ACK). For `Cancel`, re-read: already `CANCELLED` → `200`; `REJECTED` → `409`; not found / other user → `404`.

## Background workers

- Outbox relay (see `messaging.md`).
- PENDING expiry job every 30s.
- Cleanup job: published outbox rows and `processed_events` older than 7 days.

All workers stop cleanly on shutdown and use `FOR UPDATE SKIP LOCKED` or idempotent SQL so several replicas can run at once.

## Reads

- `GET /api/orders` and `/{id}` always filter by `user_id` from the JWT; another user's order → `404`, also for admins.
- `GET /api/admin/orders` and `/{id}` (`RequireRole(ADMIN)`) read the orders of every user. Read-only.
- Paginate with `page`/`per_page` (max 100), ordered by `created_at DESC`.
