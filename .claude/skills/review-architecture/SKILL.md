---
name: review-architecture
description: Review changes in this project against the REVIEW.md checklist (service boundaries, outbox, idempotent consumers, Inventory concurrency, API idempotency, timeouts, security, docs). Use when the user asks for a review of code, a PR, a diff, or a service in this repository.
---

# Architecture review

## 1. Scope

- With git: use `git diff` (uncommitted) or the branch diff against the main branch.
- Without git, or when the user names targets: review the given files/directories.
- State the reviewed scope at the top of the result.

## 2. Run the tools first

For every stack with changes, run lint and tests (commands in `CLAUDE.md`). Record the results; do **not** repeat individual lint errors as review comments, just note "lint: N issues" with the command to see them.

## 3. Read the context

Read `REVIEW.md` and the docs sections related to the changed files (`docs/architecture.md`, `docs/event-contracts.md`, `docs/api-contracts.md`, `docs/database-schema.md`).

## 4. Review

Go through every `REVIEW.md` checklist item that applies to the change. For each issue found:

- Verify it by reading the related code (callers, surrounding transaction, migrations); never infer from a diff fragment alone.
- Write a concrete scenario: event ordering / input → wrong result.
- Assign Blocker / Major / Nit per the definitions in `REVIEW.md`.

Also check whether contract/schema/flow changes updated `docs/`.

## 5. Output

```
Scope: ...
Lint/tests: ...

Blocker
- path/to/file.go:42 — <issue>. Scenario: <...>. Suggestion: <...>.

Major
- ...

Nit
- ...

Checklist sections not applicable: <sections skipped and why>
```

If there are no issues, say so explicitly and list the checklist sections that were checked. Do not change code unless the user asks.
