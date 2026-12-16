---
paths:
  - "**/*_test.go"
  - "**/tests/**"
  - "**/*.test.ts"
  - "**/*.test.tsx"
  - "services/*/tests/**"
---

# Testing

Scenarios that must exist: `docs/roadmap.md` §5. Use `/verify-consistency` to run the last-item check.

## Levels

| Level | Where | Dependencies |
|---|---|---|
| Unit | next to code (`*_test.go`, `*.test.ts`), `tests/Unit` | none; pure logic only |
| Repository / consumer | Go `internal/**` tests with build tag `integration` | real Postgres (testcontainers), real RabbitMQ when testing AMQP |
| Feature (Laravel) | `tests/Feature` | real MySQL |
| End-to-end | `tests/integration/` at repo root (Go); stops and starts containers | full `docker compose` stack |
| Load | `tests/load/` (k6 script), `tests/integration/load_test.go` (setup and checks, build tag `load`) | full stack; k6 runs in Docker |

## Rules

- Anything involving SQL, locking, transactions, or AMQP is tested against the real engine. Never mock the database or the broker in those tests.
- Go tests always run with `-race`. Before reporting done, also use `-tags=integration`; without it the repository and consumer tests are silently skipped.
- Concurrency tests start all goroutines behind a barrier (`sync.WaitGroup` + closed channel) so they truly overlap, then assert with SQL (counts, invariant query), not only with returned errors.
- Each test owns its data: unique ids per test, truncate or use a fresh schema; tests can run in parallel and in any order.
- Async assertions poll with a deadline (e.g. `require.Eventually` / helper with 10s timeout); never `time.Sleep` a fixed amount and hope.
- Event payloads are tested against the shared samples in `contracts/events/`, on both the publisher and the consumer side.
- Every bug fix comes with a test that fails before the fix.
- Test names describe behavior: `TestReserve_ConcurrentLastItem_OnlyOneSucceeds`, `test_login_with_wrong_password_returns_invalid_credentials`.
- Frontend: mock HTTP with MSW at the network level; assert on what the user sees.
