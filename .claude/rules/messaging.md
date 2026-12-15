---
paths:
  - "services/*/internal/consumer/**"
  - "services/*/internal/outbox/**"
  - "services/*/internal/messaging/**"
  - "infrastructure/rabbitmq/**"
---

# Messaging (RabbitMQ, outbox, consumers)

Source of truth: `docs/event-contracts.md`. For adding or changing an event, use the `/add-event` skill.

## Topology

- Declared only in `infrastructure/rabbitmq/definitions.json`. Services declare passively (`QueueDeclarePassive`, `ExchangeDeclarePassive`) at startup to fail fast if something is missing; they never create or modify topology.
- One exchange `commerce.events` (topic, durable). Each consumer owns `X`, `X.retry`, `X.dlq`.
- Retry queues dead-letter through the default exchange `""` with `x-dead-letter-routing-key` = the main queue name. Never back to `commerce.events`.

## Connection handling (`amqp091-go`)

- One connection per process; separate channels for publishing and for each consumer.
- Watch `NotifyClose` on connection and channels; reconnect with exponential backoff (max ~30s), then re-subscribe consumers and re-enable publisher confirms.
- `/ready` is false while disconnected.

## Outbox relay

- Producers only `INSERT` into `outbox_events` inside the business transaction. Only the relay talks to the broker.
- Loop: `BEGIN` → select ≤ 50 rows with `published_at IS NULL AND next_attempt_at <= now()` `ORDER BY created_at FOR UPDATE SKIP LOCKED` → publish them with `mandatory = true`, `DeliveryMode = Persistent`, `MessageId = event_id`, `Type = routing_key`, header `correlation_id` → wait for confirms (5s for the batch) → set `published_at` for confirmed rows; for failed ones increment `attempts`, set `last_error`, and push `next_attempt_at` back (5s, doubling, max 60s) → `COMMIT`.
- A failed publish never blocks later rows: log it, keep going, retry when `next_attempt_at` is due. Test it with 50 unroutable rows ahead of a valid one.
- Broker connection down → end the round without changing any row, so nothing is delayed after reconnecting.
- Full batch → start the next round immediately.
- Handle `NotifyReturn` (unroutable message) as a failure: it means topology is wrong.

## Consumers

- `Qos(prefetch 10–20)`, `autoAck = false`.
- Per message: parse envelope → check `version` → one DB transaction (dedupe via `processed_events`, business change, outbox reply) → commit → `Ack`.
- Classify errors with a typed error (`messaging.Permanent(err)`) checked via `errors.As`:
  - permanent (bad JSON, missing fields, unsupported version) → publish to `X.dlq` with the original body and headers, minus `x-death`, plus `x-error`; log at `ERROR`; then `Ack`.
  - dependency down (`messaging.Unavailable(err)`: DB connection errors, SQLSTATE class `08`, `57P01`–`57P03`) → pause: close the channel without acknowledging, ping the DB with backoff, then re-subscribe. Uses no retry. `/ready` is false while paused.
  - transient (anything else) → read `x-death` count for queue `X`; < 3 → `Nack(requeue=false)`; otherwise → DLQ as above.
- Never `Nack(requeue=true)`. Never `Ack` before commit.
- Each message is handled with a context derived from the consumer's root context plus a timeout (e.g. 10s) and the message's `correlation_id`.
- Shutdown: `Cancel` the consumer tag, wait for in-flight handlers (`sync.WaitGroup`), then close the channel.

## Envelope

One shared constructor per service builds `{event_id, event_type, version, occurred_at, producer, correlation_id, data}`. `event_id` is UUIDv7 and equals the outbox row id. Consumers ignore unknown fields.
