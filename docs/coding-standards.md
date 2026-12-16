# Coding Standards and Linting

> Related: [architecture.md](architecture.md) · [roadmap.md](roadmap.md) · [../REVIEW.md](../REVIEW.md)

## 1. Overview

| Stack | Format | Lint / static analysis | Config |
|---|---|---|---|
| All files | EditorConfig | — | [`.editorconfig`](../.editorconfig) |
| Go | gofumpt, goimports | golangci-lint v2 | [`.golangci.yml`](../.golangci.yml) (shared) |
| Laravel | Laravel Pint | PHPStan level 8 + Larastan | [`pint.json`](../pint.json), [`phpstan.base.neon`](../phpstan.base.neon) (shared) |
| React | Prettier | ESLint 9 + typescript-eslint (type-checked) | [`frontend/web-app/eslint.config.js`](../frontend/web-app/eslint.config.js), `.prettierrc.json` |
| OpenAPI | — | Redocly CLI (`make lint-openapi`, in Docker) | [`redocly.yaml`](../redocly.yaml) |

Principles:

- Lint must pass with **0 warnings** (`--max-warnings 0`), not just 0 errors.
- Every `nolint`, `@phpstan-ignore` or `eslint-disable` names the rule and gives a reason.
- Rules that encode an architecture rule are never disabled (see section 5).

## 2. Scaffolding without losing config files

`composer create-project` refuses a non-empty directory, and `create-vite` overwrites `eslint.config.js`. Scaffold into a temporary directory, then copy over while keeping existing files:

```bash
# Laravel
composer create-project laravel/laravel /tmp/auth-service
rsync -a --ignore-existing /tmp/auth-service/ services/auth-service/

# React
npm create vite@latest /tmp/web-app -- --template react-ts
rsync -a --ignore-existing /tmp/web-app/ frontend/web-app/
```

## 3. React + TypeScript

### 3.1. Setup

```bash
cd frontend/web-app
npm i -D eslint @eslint/js typescript-eslint globals \
  eslint-plugin-react eslint-plugin-react-hooks eslint-plugin-react-refresh \
  eslint-plugin-jsx-a11y @tanstack/eslint-plugin-query \
  eslint-plugin-simple-import-sort eslint-config-prettier prettier
```

`package.json` (must keep `"type": "module"`, which the Vite template sets):

```json
{
  "scripts": {
    "lint": "eslint . --max-warnings 0",
    "lint:fix": "eslint . --fix",
    "format": "prettier --write .",
    "format:check": "prettier --check .",
    "typecheck": "tsc -b",
    "test": "vitest run"
  }
}
```

Two versions are held back on purpose: ESLint 9 (`eslint-plugin-react` and `eslint-plugin-jsx-a11y` follow it) and TypeScript 5.9 (what typescript-eslint is verified with here). `create-vite` installs newer ones and Oxlint; replace them when scaffolding.

In `tsconfig.app.json`, also enable `"strict": true`, `"noUncheckedIndexedAccess": true`, `"exactOptionalPropertyTypes": true`, `"noImplicitOverride": true`, and add the alias `"@/*": ["src/*"]`.

### 3.2. Project-specific rules

| Rule | Reason |
|---|---|
| No `import axios` outside `src/lib/http.ts` | Every request goes through one client: attaches the token, handles `401`, normalizes errors from the envelope |
| No imports of `@/features/x/internal/...` | A feature exposes its API through `index.ts` only; prevents cross-feature coupling |
| No `localStorage` (except `features/cart`) | Tokens live in memory + `sessionStorage` ([architecture.md §8](architecture.md#8-security)) |
| No `Math.random()` | `Idempotency-Key` is generated with `crypto.randomUUID()` |
| `switch-exhaustiveness-check` | `switch (order.status)` must handle `PENDING/CONFIRMED/REJECTED/CANCELLED` |
| `no-floating-promises`, `no-misused-promises` | No forgotten promises (mutations, refetches) |
| `@tanstack/eslint-plugin-query` | Query keys include every dependency; no `QueryClient` created during render |

## 4. Laravel (Auth, Product)

### 4.1. Setup (per service)

```bash
composer require --dev laravel/pint larastan/larastan phpstan/phpstan-strict-rules
```

`services/<service>/phpstan.neon`:

```neon
includes:
    - vendor/larastan/larastan/extension.neon
    - vendor/phpstan/phpstan-strict-rules/rules.neon
    - ../../phpstan.base.neon

parameters:
    paths:
        - app
        - config
        - database
        - routes
        - tests
```

`composer.json`:

```json
{
  "scripts": {
    "lint": [
      "pint --test --config ../../pint.json",
      "phpstan analyse --memory-limit=1G --no-progress"
    ],
    "format": "pint --config ../../pint.json"
  }
}
```

### 4.2. Main rules

| Rule | Reason |
|---|---|
| `declare_strict_types` | No implicit type juggling, especially for prices (`int`) |
| `strict_comparison`, `strict_param` | `===`, `in_array(..., true)` |
| PHPStan level 8 + strict rules | Catches nulls, return types, loose comparisons |
| Larastan `checkModelProperties` | Catches misspelled model attributes |
| Larastan `checkOctaneCompatibility` | No state kept between requests when running on Octane |

Conventions lint cannot enforce, checked in review: Form Requests for validation, API Resources for responses, no `env()` outside `config/`, prices as `int`.

## 5. Go (Order, Inventory)

### 5.1. Setup and usage

```bash
# Install golangci-lint v2: https://golangci-lint.run/welcome/install/
cd services/order-service
golangci-lint run ./...
golangci-lint fmt ./...
go vet ./...
go test -race ./...                      # unit tests only, fast
go test -race -tags=integration ./...    # also repository/consumer tests, needs Docker
```

Concurrency and duplicate-delivery tests carry the `integration` build tag, so plain `go test ./...` **silently skips them**. Run the second command before reporting work as done and in CI.

Module path: `github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/<service>`; it must match `goimports.local-prefixes` in `.golangci.yml`.

### 5.2. Project-specific rules

| Rule | Blocks | Reason |
|---|---|---|
| `depguard` | `gorm`, `lib/pq`, `streadway/amqp`, `logrus` | pgx + plain SQL; amqp091-go; slog |
| `forbidigo` | `fmt.Print*`, `log.Print*/Fatal*` | Structured logging via `slog`, with `correlation_id` |
| `forbidigo` | `http.Get/Post`, `http.DefaultClient` | Every outbound call needs a timeout and a context |
| `forbidigo` | `context.TODO()` | Context flows from the request/consumer down to the repository |
| `noctx`, `contextcheck`, `containedctx` | Requests without context, broken context chains, context stored in structs | Timeouts and graceful shutdown work correctly |
| `rowserrcheck`, `sqlclosecheck` | Missing `rows.Err()` / `rows.Close()` | Connection pool leaks under load |
| `exhaustive` | `switch` with missing cases | Order/reservation status, consumer error kinds |
| `sloglint` | Dynamic messages, non-snake_case keys | Searchable logs |
| `errorlint` | `err == ErrX`, `%v` when wrapping | Classify transient/permanent errors with `errors.Is/As` |

`go test -race -tags=integration` is mandatory in CI, not optional.

## 6. Running everything

After Day 1 the goal is a root `make lint` that runs, in order: `golangci-lint` for both Go services, `composer lint` for both Laravel services, and `npm run lint && npm run typecheck && npm run format:check` for the frontend.
