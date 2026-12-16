# Event Contracts

> Related: [architecture.md](architecture.md) · [database-schema.md](database-schema.md) · [api-contracts.md](api-contracts.md)

## 1. Common envelope

Every event shares the same envelope. `data` depends on `event_type`.

```json
{
  "event_id": "019a1234-0000-7000-8000-000000000001",
  "event_type": "order.created",
  "version": 1,
  "occurred_at": "2026-12-14T10:00:00Z",
  "producer": "order-service",
  "correlation_id": "b1f4c2...",
  "data": { }
}
```

| Field | Meaning |
|---|---|
| `event_id` | UUIDv7, = `outbox_events.id`; the consumer's dedupe key |
| `event_type` | = routing key |
| `version` | Integer; bumped on incompatible changes |
| `occurred_at` | When the business fact happened (UTC, RFC 3339) |
| `producer` | Service that emitted the event |
| `correlation_id` | Taken from the originating HTTP request, for cross-service tracing |

AMQP properties when publishing:

| Property | Value |
|---|---|
| `message_id` | `event_id` |
| `type` | `event_type` |
| `content_type` | `application/json` |
| `delivery_mode` | `2` (persistent) |
| `headers.correlation_id` | `correlation_id` |

Publishers enable **publisher confirms** and set `published_at` only after the broker confirms.

## 2. Events

### 2.1. `order.created` (v1)

Publisher: Order · Consumer: Inventory

```json
{
  "event_type": "order.created",
  "version": 1,
  "data": {
    "order_id": "019a1234-5678-7000-8000-123456789abc",
    "user_id": 1001,
    "items": [
      { "product_id": 101, "quantity": 2 },
      { "product_id": 102, "quantity": 1 }
    ]
  }
}
```

`items` must be enough for Inventory to reserve without calling back into Order Service.

### 2.2. `order.cancelled` (v1)

Publisher: Order (user cancel or PENDING timeout) · Consumer: Inventory

```json
{
  "event_type": "order.cancelled",
  "version": 1,
  "data": {
    "order_id": "019a1234-5678-7000-8000-123456789abc",
    "reason": "USER_CANCELLED"
  }
}
```

`reason`: `USER_CANCELLED` | `TIMEOUT`.

### 2.3. `inventory.reserved` (v1)

Publisher: Inventory · Consumer: Order

```json
{
  "event_type": "inventory.reserved",
  "version": 1,
  "data": {
    "order_id": "019a1234-5678-7000-8000-123456789abc",
    "items": [
      { "product_id": 101, "quantity": 2 },
      { "product_id": 102, "quantity": 1 }
    ]
  }
}
```

### 2.4. `inventory.reservation_failed` (v1)

Publisher: Inventory · Consumer: Order

```json
{
  "event_type": "inventory.reservation_failed",
  "version": 1,
  "data": {
    "order_id": "019a1234-5678-7000-8000-123456789abc",
    "reason": "INSUFFICIENT_STOCK",
    "product_id": 101
  }
}
```

`reason`: `INSUFFICIENT_STOCK` (not enough stock) | `PRODUCT_NOT_FOUND` (no stock row). `product_id` is the first product that failed.

No event is emitted when Inventory skips an `order.created` because of a tombstone: that order is already `CANCELLED`/`REJECTED` on the Order side, so no reply is needed.

## 3. Topology

All exchanges and queues are declared in `infrastructure/rabbitmq/definitions.json` and loaded when RabbitMQ starts. Services only declare passively to verify; they never create topology.

Exchange: `commerce.events`, type `topic`, durable.

| Queue | Bindings | Consumer |
|---|---|---|
| `inventory.order-events` | `order.created`, `order.cancelled` | Inventory |
| `inventory.order-events.retry` | — | (none) |
| `inventory.order-events.dlq` | — | Operator |
| `order.inventory-events` | `inventory.reserved`, `inventory.reservation_failed` | Order |
| `order.inventory-events.retry` | — | (none) |
| `order.inventory-events.dlq` | — | Operator |

All queues are durable; quorum or classic both work (classic is enough for a single-node demo).

### 3.1. Retry and DLQ

```mermaid
flowchart LR
    EX[commerce.events] -->|binding| Q[inventory.order-events]
    Q -->|nack requeue=false<br/>DLX '' → .retry| R[inventory.order-events.retry<br/>TTL 5s]
    R -->|TTL expires<br/>DLX '' → main queue| Q
    Q -.->|consumer publishes directly<br/>after 3 retries or a permanent error| D[inventory.order-events.dlq]
```

Arguments:

| Queue | Arguments |
|---|---|
| `X` (main queue) | `x-dead-letter-exchange: ""`, `x-dead-letter-routing-key: "X.retry"` |
| `X.retry` | `x-message-ttl: 5000`, `x-dead-letter-exchange: ""`, `x-dead-letter-routing-key: "X"` |
| `X.dlq` | — |

**Why dead-letter through the default exchange `""`:** if the retry queue sent messages back to `commerce.events` with the original routing key, they would be delivered again to *every* queue bound to that key, including consumers that already succeeded. Going through the default exchange with routing key = queue name returns the message only to its own queue.

## 4. Consumer rules

- Manual ACK, `prefetch` 10–20.
- Handle inside one DB transaction; ACK **after** commit.
- Dedupe with `processed_events` in the same transaction.
- Error classification:

| Kind | Examples | Handling |
|---|---|---|
| Success / already handled / stale event | Committed; `event_id` already present; order no longer `PENDING` | `ack` |
| Dependency down | DB unreachable (connection refused or lost, server shutting down) | **Pause the consumer** (see below); uses no retry |
| Transient | Statement timeout, deadlock | If `x-death` (queue = X, reason = rejected) < 3 → `nack(requeue=false)` to retry; otherwise publish to `X.dlq` then `ack` |
| Permanent | Bad JSON, missing field, unsupported `version` | Publish to `X.dlq` then `ack` |

- Read the type from the envelope, not from the delivery's routing key: after a retry that key is the name of the queue.
- Up to `prefetch` messages are handled in parallel, so even events of one order can overlap.
- Retries: 3, so a message is handled at most 4 times before the DLQ.
- Never `nack(requeue=true)`: a failing message would loop forever and block the queue.
- **Pausing:** when the DB is unreachable, close the consumer channel without acknowledging, ping the DB with backoff (max ~30s), and subscribe again once it answers. RabbitMQ puts the unacknowledged messages back in the queue. Retries only cover about 15 seconds, so without pausing, a one-minute DB outage would send every message to the DLQ, and an `order.cancelled` stuck there keeps its stock reserved.
- When publishing to the DLQ, drop the `x-death` header so that a replayed message gets its full set of retries, and add `x-error` with the cause.
- Connection: reconnect connection and channel automatically when closed (`amqp091-go` does not). A consumer reports `/ready` only once subscribed.
- Graceful shutdown: stop receiving (`Cancel` the consumer), finish in-flight messages, then close the channel.

### 4.1. Handling the DLQ

DLQ messages need a human, so log every one at `ERROR` with `event_type` and `order_id`. Replay `order.cancelled` first: nothing else releases its stock. Once the cause is fixed, move them back to the main queue from the RabbitMQ Management UI (Shovel / Move messages). If an order is stuck because its message is in the DLQ, the PENDING timeout job moves it to `REJECTED` after 2 minutes.

## 5. Versioning

- Adding an (optional) field does **not** bump the version; consumers must ignore unknown fields.
- Renaming, removing, retyping, or changing the meaning of a field → bump `version`. The publisher emits v1 and v2 side by side during the transition.
- A consumer receiving an unsupported `version` → DLQ.
- Each event version has one sample in `contracts/events/<event_type>.v<version>.json`. The publisher's tests check that they produce that shape and the consumer's tests parse the same file, so an incompatible change fails a test in one of the services.
