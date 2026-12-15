# REVIEW.md

Review guidance for this project (human reviewers and Claude code review). Linters already catch formatting, imports, types, missing contexts and unclosed rows; **do not repeat lint findings here**. Focus on what lint cannot see.

## Severity

- **Blocker:** breaks an invariant below, loses data, oversells, or opens a security hole.
- **Major:** deviates from the contracts in `docs/`, lacks tests for a new flow, mishandles errors.
- **Nit:** naming, structure. Group into one line; never blocks a merge.

Every comment states a concrete scenario that leads to the bug (input / event ordering → wrong result). No scenario, no Blocker.

## Checklist

### Service boundaries

- [ ] No access to another service's DB; no cross-service FK/JOIN.
- [ ] Order ↔ Inventory only through events; no new REST between them.
- [ ] New `/internal/` endpoints are not exposed through Nginx.

### Transactions and outbox

- [ ] Business writes + `outbox_events` writes happen in the **same** transaction. No direct `Publish` in handlers/services.
- [ ] No network calls (HTTP, AMQP) while holding a business transaction (except the outbox relay, which has a timeout).
- [ ] Transactions have `defer tx.Rollback(ctx)` and commit in one place.

### Consumers

- [ ] Dedupe via `processed_events` in the same transaction as the change.
- [ ] ACK after commit; transient errors → retry; DB unreachable → consumer pauses; permanent errors → DLQ; never `requeue=true`.
- [ ] Handler stays correct when: a message arrives twice; `order.cancelled` arrives before `order.created`; two messages for the same order are handled in parallel.
- [ ] Status transitions are conditional: `WHERE status = ...`.

### Inventory and concurrency

- [ ] Reservation uses `UPDATE ... WHERE available_quantity >= n` and checks `RowsAffected`; never SELECT-then-UPDATE.
- [ ] Multiple products: ascending `product_id` order for both reserve and release; reserving is all or nothing.
- [ ] The advisory lock on `order_id` is still at the start of the handler.
- [ ] No `CHECK` constraint removed to "fix" a failing test.

### API and idempotency

- [ ] Responses and error codes match `docs/api-contracts.md`.
- [ ] `POST /api/orders`: same key + same body → existing order; different body → `422`, also when the insert race is lost; two concurrent requests never create two orders.
- [ ] Prices come from Product Service, never from the request.
- [ ] Another user's order returns `404`, not `403`.

### Errors and timeouts

- [ ] Outbound calls have timeouts; a failing dependency returns `503` quickly instead of hanging.
- [ ] Errors are never swallowed; logs include `correlation_id` and `order_id`.
- [ ] Graceful shutdown never abandons an in-flight message.

### Data

- [ ] Money is an integer.
- [ ] New migrations have a down migration; old migrations are not edited.
- [ ] New queries on large tables (`orders`, `outbox_events`, `inventory_reservations`) have an index.

### Security

- [ ] Product/Inventory write endpoints check `role = ADMIN`.
- [ ] JWTs are verified for signature + `iss`, `aud`, `exp`; never decoded without verification.
- [ ] Tokens, passwords and the `Authorization` header are never logged.
- [ ] The frontend never stores tokens in `localStorage`.

### Tests and docs

- [ ] New flows have tests; changes to Inventory/consumers have concurrency or duplicate-delivery tests.
- [ ] Contract/schema/flow changes update `docs/` in the same change.

## Do not comment on

- Formatting, import order, types: the linters/formatters handle these.
- Feature suggestions outside the scope in `docs/roadmap.md`.
- Replacing pgx with an ORM, or the saga with REST: these are deliberate decisions.
