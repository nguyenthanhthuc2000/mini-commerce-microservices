---
name: verify-consistency
description: Run the last-item scenario (1000 concurrent orders, stock of 1) and check Order/Inventory data invariants with SQL. Use after changing the order flow, consumers, outbox, or reservation logic, or when the user asks whether the system is still consistent / overselling.
---

# Verify consistency

Scenario details: `docs/roadmap.md` §5.1. Pass/fail is decided by SQL, not by HTTP responses.

## 1. Preconditions

- `docker compose ps`: every service healthy. If not, stop and report which one is failing (with `docker compose logs --tail=50 <service>`).
- `k6` is installed. If it is not, ask the user to install it; do not install it yourself.

## 2. Run

If `make test-last-item` exists, run it. Otherwise:

1. Set product 101 to `available=1, reserved=0` (via the adjustments API or SQL on `inventory_db`).
2. `k6 run tests/load/last-item.js`; record the number of `202` and `503` responses.
3. Wait until `inventory.order-events`, `order.inventory-events` and both `.retry` queues hold 0 messages (`curl -u guest:guest http://localhost:15672/api/queues`), with a 120s timeout.

## 3. Checks

```sql
-- order_db
SELECT status, reject_reason, count(*) FROM orders GROUP BY 1, 2;
SELECT count(*) FROM outbox_events WHERE published_at IS NULL;

-- inventory_db
SELECT available_quantity, reserved_quantity FROM stocks WHERE product_id = 101;
SELECT status, count(*) FROM inventory_reservations WHERE product_id = 101 GROUP BY 1;
SELECT count(*) FROM outbox_events WHERE published_at IS NULL;

-- invariant: reserved_quantity matches the sum of RESERVED reservations (expect 0 rows)
SELECT s.product_id
FROM stocks s
LEFT JOIN inventory_reservations r ON r.product_id = s.product_id AND r.status = 'RESERVED'
GROUP BY s.product_id, s.reserved_quantity
HAVING s.reserved_quantity <> COALESCE(SUM(r.quantity), 0);
```

Also check the message count of both `.dlq` queues.

## 4. Report

Expected vs. actual table:

| Check | Expected |
|---|---|
| `CONFIRMED` | 1 |
| `REJECTED / INSUFFICIENT_STOCK` | number of `202` − 1 |
| `PENDING` | 0 |
| stock available / reserved | 0 / 1 |
| `RESERVED` reservations | 1 |
| unpublished outbox rows | 0 / 0 |
| reserved invariant | 0 rows |
| DLQ | 0 / 0 |

Any mismatch is a failure: state which row is off, a hypothesis for the cause, and the relevant logs (filtered by `order_id`/`correlation_id`). Do not change code in this skill unless the user asks.
