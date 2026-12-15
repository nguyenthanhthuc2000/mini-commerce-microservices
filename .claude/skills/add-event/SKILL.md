---
name: add-event
description: Add or change a RabbitMQ event end to end (contract, topology, outbox, consumer, tests). Use when a task involves a new event, routing key, queue, consumer, or publisher in Order/Inventory Service.
---

# Add / change an event

Follow the steps in order. Do not skip any; if a step does not apply, say why.

## 1. Contract first, code second

Read `docs/event-contracts.md` and `docs/architecture.md` §4.2 and §6.

- New event: add an entry to `docs/event-contracts.md` §2 (routing key, publisher, consumer, `data`, JSON example, version 1) and a row to the table in `docs/architecture.md` §4.2.
- Changing an existing event: follow §5 Versioning. Adding an optional field → keep the version. Incompatible change → `version + 1`, and the publisher emits both versions during the transition.
- Add or update the sample in `contracts/events/` and use it in the publisher and consumer tests.
- Ask the user if any of these is unclear: who publishes, who consumes, what happens when the event is duplicated or arrives out of order.

## 2. Topology

Edit `infrastructure/rabbitmq/definitions.json`:

- New binding from `commerce.events` to the consumer's main queue.
- New consumer: create the full set `X`, `X.retry`, `X.dlq` with the arguments in `docs/event-contracts.md` §3.1. Retry dead-letters through the `""` exchange, **not** back to `commerce.events`.

## 3. Publisher (through the outbox)

- Write the event to `outbox_events` in the **same transaction** as the business change. Never call `Publish` from a handler/service.
- `id` = `event_id` (UUIDv7); `payload` = the full envelope; fill `correlation_id` from the context.
- The Go payload struct has `json` tags and goes through one shared envelope constructor, never a hand-built map.

## 4. Consumer

In `internal/consumer/`:

1. Parse the envelope; bad JSON / unknown `version` → DLQ (permanent error).
2. Begin a transaction; `INSERT INTO processed_events ... ON CONFLICT DO NOTHING`; 0 rows → commit, ACK.
3. If the work is per order: `pg_advisory_xact_lock(hashtext(order_id::text))`.
4. Change status conditionally with `WHERE status = ...`; 0 rows → stale event, commit, ACK.
5. Write the reply event (if any) to the outbox in the same transaction.
6. Commit, then ACK. Transient errors → retry via `x-death`, DLQ after 3 retries. DB unreachable → pause the consumer, do not spend retries.
7. Add the new `case` to the `switch` on `event_type` (the `exhaustive` linter flags missing ones).

## 5. Required tests

- Successful handling → correct DB state + reply event in the outbox.
- Same `event_id` delivered twice → handled once.
- Reverse ordering relative to related events (if any) → final state still correct.
- Malformed payload → DLQ, no retry.

Use a real DB (testcontainers or the test DB in compose). Do not mock the DB for these tests.

## 6. Finish

- `golangci-lint run ./... && go test -race -tags=integration ./...` in every service touched.
- List the changed files, docs included. If a test could not be written, say so.
