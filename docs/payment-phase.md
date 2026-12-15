# Online payment — Phase 2 (planned)

> **Status: planned, not implemented.** Nothing here applies to the 14-day scope. Until this phase starts, the contracts in the other docs are the source of truth. When it starts, move each part into the matching doc in the same change as the code.
>
> Related: [architecture.md](architecture.md) · [database-schema.md](database-schema.md) · [api-contracts.md](api-contracts.md) · [event-contracts.md](event-contracts.md) · [roadmap.md](roadmap.md)

## 1. Scope

**In:** a Payment Service (Go + PostgreSQL `payment_db`), a mock provider, payment deadline, full refunds, webhooks, reconciliation.

**Out:** real providers, card data, partial refunds, multiple currencies, and a ledger with accounts and balances. A ledger is needed when the system holds money for others (wallet, marketplace); here customers pay a single shop.

The existing invariants still hold: own database, no cross-service foreign keys, outbox, idempotent consumers, integer VND. Payment talks to Order only through RabbitMQ.

## 2. Flow

`POST /api/orders` gains an optional `payment_method`: `COD` (default) or `ONLINE`.

- **COD:** unchanged. `inventory.reserved` moves the order straight to `CONFIRMED`, the reservation stays `RESERVED`, and Payment Service creates no payment. Existing clients and the load tests keep working.
- **ONLINE:** the steps below.

1. Inventory reserves stock → Order moves `PENDING → AWAITING_PAYMENT`, sets `payment_expires_at = now() + 15 minutes`, and emits `order.awaiting_payment`.
2. Payment stores the amount owed from that event. The amount never comes from the client.
3. The customer calls `POST /api/payments`. Payment saves a `PROCESSING` row and commits, **then** calls the provider.
4. The provider reports the result through a webhook. Payment stores it and emits `payment.succeeded`.
5. Order moves `AWAITING_PAYMENT → CONFIRMED` and emits `order.confirmed`. Inventory moves the reservation `RESERVED → COMMITTED`.

A failed payment leaves the order in `AWAITING_PAYMENT`, so the customer can try again until the deadline.

```mermaid
stateDiagram-v2
    [*] --> PENDING
    PENDING --> CONFIRMED: inventory.reserved (COD)
    PENDING --> AWAITING_PAYMENT: inventory.reserved (ONLINE)
    PENDING --> REJECTED: reservation_failed / timeout
    PENDING --> CANCELLED: user cancel
    AWAITING_PAYMENT --> CONFIRMED: payment.succeeded
    AWAITING_PAYMENT --> REJECTED: payment deadline (PAYMENT_TIMEOUT)
    AWAITING_PAYMENT --> CANCELLED: user cancel
    CONFIRMED --> CANCELLED: user cancel (refund if ONLINE)
```

Cancelling an order and missing the payment deadline both emit `order.cancelled`, as the PENDING timeout does today.

## 3. Refunds and late payments

**Payment alone decides refunds**, based on `order.cancelled`:

| Payment state when `order.cancelled` arrives | Action |
|---|---|
| No payment (including every COD order), or `FAILED` | Write the tombstone; new payments are refused |
| `PROCESSING` | Write the tombstone; if the payment later succeeds, refund it |
| `SUCCEEDED` | Create a refund |

If `payment.succeeded` reaches an order that is already `CANCELLED` or `REJECTED`, Order's conditional update affects 0 rows: ACK and ignore. No money is lost, because that order has emitted `order.cancelled`.

Creating a payment, applying a provider result, and handling `order.cancelled` all take `pg_advisory_xact_lock(hashtext(order_id::text))` first.

## 4. Events

| Event | Publisher | Consumer | `data` |
|---|---|---|---|
| `order.awaiting_payment` (ONLINE only) | Order | Payment | `order_id`, `user_id`, `amount`, `currency`, `expires_at` |
| `order.confirmed` (ONLINE only) | Order | Inventory | `order_id` |
| `order.cancelled` (existing) | Order | Inventory, **Payment** | adds reason `PAYMENT_TIMEOUT` |
| `payment.succeeded` | Payment | Order | `order_id`, `payment_id`, `amount` |

New queues, each with `.retry` and `.dlq`: `payment.order-events`, `order.payment-events`. `inventory.order-events` gains a binding for `order.confirmed`.

## 5. Schema — PostgreSQL `payment_db`

Plus the shared `outbox_events` and `processed_events` tables.

```sql
-- Local copy of what each order owes, from order.awaiting_payment.
CREATE TABLE payable_orders (
    order_id   UUID PRIMARY KEY,                        -- logical ref → order
    user_id    BIGINT      NOT NULL,
    amount     BIGINT      NOT NULL CHECK (amount > 0),
    currency   CHAR(3)     NOT NULL CHECK (currency = 'VND'),
    expires_at TIMESTAMPTZ NOT NULL
);

-- Tombstone: order.cancelled may arrive before order.awaiting_payment.
CREATE TABLE cancelled_orders (
    order_id     UUID PRIMARY KEY,
    cancelled_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE payments (
    id                  UUID PRIMARY KEY,               -- also the idempotency key sent to the provider
    order_id            UUID         NOT NULL REFERENCES payable_orders(order_id),
    user_id             BIGINT       NOT NULL,
    provider            VARCHAR(50)  NOT NULL,
    provider_payment_id VARCHAR(255),
    amount              BIGINT       NOT NULL CHECK (amount > 0),
    currency            CHAR(3)      NOT NULL CHECK (currency = 'VND'),
    status              VARCHAR(20)  NOT NULL CHECK (status IN ('PROCESSING', 'SUCCEEDED', 'FAILED')),
    idempotency_key     VARCHAR(100) NOT NULL,
    request_hash        CHAR(64)     NOT NULL,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT uq_payments_user_idempotency UNIQUE (user_id, idempotency_key),
    CONSTRAINT uq_payments_provider_ref     UNIQUE (provider, provider_payment_id)
);

-- At most one live or successful payment per order: the last line of defense against double charging.
CREATE UNIQUE INDEX uq_payments_one_live ON payments (order_id) WHERE status <> 'FAILED';

-- History of calls to the provider for one payment.
CREATE TABLE payment_attempts (
    id             UUID PRIMARY KEY,
    payment_id     UUID        NOT NULL REFERENCES payments(id),
    attempt_number INTEGER     NOT NULL CHECK (attempt_number > 0),
    status         VARCHAR(20) NOT NULL CHECK (status IN ('STARTED', 'ACCEPTED', 'DECLINED', 'UNKNOWN')),
    failure_code   VARCHAR(100),
    started_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at   TIMESTAMPTZ,
    CONSTRAINT uq_attempt_number UNIQUE (payment_id, attempt_number)
);

-- Full refunds only, so at most one per payment.
CREATE TABLE refunds (
    id                 UUID PRIMARY KEY,                -- also the idempotency key sent to the provider
    payment_id         UUID        NOT NULL UNIQUE REFERENCES payments(id),
    provider_refund_id VARCHAR(255),
    amount             BIGINT      NOT NULL CHECK (amount > 0),
    status             VARCHAR(20) NOT NULL CHECK (status IN ('PENDING', 'PROCESSING', 'SUCCEEDED', 'FAILED')),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Providers resend webhooks; the primary key deduplicates them.
CREATE TABLE payment_webhook_events (
    provider          VARCHAR(50)  NOT NULL,
    provider_event_id VARCHAR(255) NOT NULL,
    payload           JSONB        NOT NULL,
    received_at       TIMESTAMPTZ  NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, provider_event_id)
);
```

Changes in existing services:

- `orders`: column `payment_method` (`COD` / `ONLINE`, `NOT NULL DEFAULT 'COD'`, part of `request_hash`), status `AWAITING_PAYMENT`, reject reason `PAYMENT_TIMEOUT`, column `payment_expires_at`.
- `inventory_reservations`: status `COMMITTED`. Committing subtracts the quantity from `reserved_quantity`; cancelling a committed order returns it to `available_quantity`.
- The stock ledger invariant becomes `available + reserved + SUM(COMMITTED quantity) = SUM(stock_adjustments.delta)`.

## 6. API

| Method | Endpoint | Auth | Description |
|---|---|---|---|
| POST | `/api/payments` | User | Body `{ "order_id": "..." }`, requires `Idempotency-Key`. Returns `202` |
| GET | `/api/payments/{id}` | User | Payment status; another user's payment → `404` |
| POST | `/api/payments/webhooks/{provider}` | HMAC signature | Provider callback, no JWT |

Same key with a different body → `422`. The order has a live payment, is cancelled, or is past its deadline → `409`.

## 7. Provider rules

- Never call the provider inside a database transaction: a rollback cannot undo a charge.
- A timeout means **unknown**, not failed. The payment stays `PROCESSING`; only a definitive answer from the provider moves it to `FAILED`.
- Retries send the same `payments.id` / `refunds.id` as the provider's idempotency key.
- A webhook carries our `payments.id`, so it can be matched even if it arrives before the provider's response.
- Verify the webhook signature and compare the amount with `payments.amount`. Insert the webhook row and apply its effect in one transaction.
- A reconciliation job asks the provider about payments and refunds stuck in `PROCESSING`. Refunds run from a background worker.
- Never store card numbers, CVV, or provider secrets in the database or logs.

## 8. Required tests

| Scenario | Expected |
|---|---|
| Two concurrent payments for one order | One live payment, one charge |
| Provider charges but its response is lost | Reconciliation marks it `SUCCEEDED`; one charge |
| Same webhook delivered twice | One `payment.succeeded` |
| Payment succeeds after the order expired or was cancelled | Order does not become `CONFIRMED`; exactly one refund; stock returned |
| User cancels a `CONFIRMED` online order | One refund; stock returned |
| COD order, Payment Service down | Order still becomes `CONFIRMED` |
| `order.cancelled` before `order.awaiting_payment` | New payments are refused |
