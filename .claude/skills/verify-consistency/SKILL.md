---
name: verify-consistency
description: Run the last-item scenario (1000 concurrent orders, stock of 1) and check Order/Inventory data invariants with SQL. Use after changing the order flow, consumers, outbox, or reservation logic, or when the user asks whether the system is still consistent / overselling.
---

# Verify consistency

Scenario details: `docs/roadmap.md` §5.1. Pass/fail is decided by SQL, not by HTTP responses.

## 1. Preconditions

- `docker compose ps`: every service healthy. If not, stop and report which one is failing (with `docker compose logs --tail=50 <service>`).
- k6 runs from its Docker image, nothing to install.

## 2. Run

`make test-last-item`. It creates a product with stock 1, sends 1000 orders, waits until the system is idle, and checks everything in the table below. `make test-load` adds the variants of `docs/roadmap.md` §5.2. The log shows the k6 numbers.

## 3. Checks

The test runs these itself; use them to investigate a failure.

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

-- invariant: reserved_quantity matches the sum of RESERVED reservations (expect 0 rows)
SELECT s.product_id
FROM stocks s
LEFT JOIN inventory_reservations r ON r.product_id = s.product_id AND r.status = 'RESERVED'
GROUP BY s.product_id, s.reserved_quantity
HAVING s.reserved_quantity <> COALESCE(SUM(r.quantity), 0);

-- invariant: available + reserved matches the sum of adjustments (expect 0 rows)
SELECT s.product_id
FROM stocks s
LEFT JOIN stock_adjustments a ON a.product_id = s.product_id
GROUP BY s.product_id, s.available_quantity, s.reserved_quantity
HAVING s.available_quantity + s.reserved_quantity <> COALESCE(SUM(a.delta), 0);
```

Also check the message count of both `.dlq` queues.

## 4. Report

Expected vs. actual table:

| Check | Expected |
|---|---|
| `CONFIRMED` | 1 |
| total orders | ≥ number of `202` |
| `REJECTED / INSUFFICIENT_STOCK` | total orders − 1 |
| `PENDING` | 0 |
| stock available / reserved | 0 / 1 |
| `RESERVED` reservations | 1 |
| unpublished outbox rows | 0 / 0 |
| reserved invariant | 0 rows |
| adjustments invariant | 0 rows |
| DLQ | 0 / 0 |

Any mismatch is a failure: state which row is off, a hypothesis for the cause, and the relevant logs (filtered by `order_id`/`correlation_id`). Do not change code in this skill unless the user asks.
