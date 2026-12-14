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
- Loop: `BEGIN` → select ≤ 50 unpublished rows `ORDER BY created_at FOR UPDATE SKIP LOCKED` → publish each with `mandatory = true`, `DeliveryMode = Persistent`, `MessageId = event_id`, `Type = routing_key`, header `correlation_id` → wait for confirms (5s timeout) → set `published_at` for confirmed rows; increment `attempts` and set `last_error` for failed ones → `COMMIT`.
- A failed publish never blocks later rows forever: log it, keep going, retry on the next round.
- Handle `NotifyReturn` (unroutable message) as a failure: it means topology is wrong.

## Consumers

- `Qos(prefetch 10–20)`, `autoAck = false`.
- Per message: parse envelope → check `version` → one DB transaction (dedupe via `processed_events`, business change, outbox reply) → commit → `Ack`.
- Classify errors with a typed error (`messaging.Permanent(err)`) checked via `errors.As`:
  - permanent (bad JSON, missing fields, unsupported version) → publish to `X.dlq` with the original body and headers plus `x-error`, then `Ack`.
  - transient (anything else) → read `x-death` count for queue `X`; < 3 → `Nack(requeue=false)`; otherwise → DLQ as above.
- Never `Nack(requeue=true)`. Never `Ack` before commit.
- Each message is handled with a context derived from the consumer's root context plus a timeout (e.g. 10s) and the message's `correlation_id`.
- Shutdown: `Cancel` the consumer tag, wait for in-flight handlers (`sync.WaitGroup`), then close the channel.

## Envelope

One shared constructor per service builds `{event_id, event_type, version, occurred_at, producer, correlation_id, data}`. `event_id` is UUIDv7 and equals the outbox row id. Consumers ignore unknown fields.
