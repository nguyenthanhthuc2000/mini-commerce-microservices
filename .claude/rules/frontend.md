---
paths:
  - "frontend/**"
---

# Frontend (React + TypeScript)

Lint config: `frontend/web-app/eslint.config.js`; standards: `docs/coding-standards.md` §3.

## Structure

```
src/
  app/                 # providers (QueryClient, router), App, routes
  features/
    auth/              # api.ts, hooks.ts, store.ts, components/, pages/, index.ts
    products/
    cart/
    orders/
    admin/             # only for role ADMIN; the services enforce it
  components/          # shared, presentational only, no API calls
  lib/
    http.ts            # the only axios instance
    errors.ts          # ApiError type, envelope parsing
  types/               # shared API types mirroring docs/api-contracts.md
```

A feature exposes its public API through `index.ts`; other features import only from there.

## Rules

- **Server state** (products, stock, orders) only in TanStack Query. **Client state** (auth token, cart) only in Zustand. Never copy query data into Zustand.
- **HTTP** only through `src/lib/http.ts`: base URL `/api`, attaches `Authorization`, sends `X-Correlation-ID` when present, on `401` clears auth and redirects to login, and converts the error envelope into `ApiError { code, message, details, status }`.
- **Types** for requests/responses mirror `docs/api-contracts.md`. Money is `number` (integer VND), formatted only at render with `Intl.NumberFormat('vi-VN', { style: 'currency', currency: 'VND' })`. Never do arithmetic on formatted strings.
- **Token:** memory + `sessionStorage` via the auth store. Never `localStorage`, never cookies set from JS.
- **Cart:** persisted with Zustand `persist` (localStorage allowed here only). Stores `product_id` and `quantity`; displayed prices come from queries and are informational. The server computes totals.
- **Checkout:**
  - Generate the `Idempotency-Key` with `crypto.randomUUID()` once per checkout attempt; keep it in component/store state so double clicks and retries reuse it. Generate a new one only after the cart changes or the order finishes.
  - Disable the submit button while the mutation is pending.
  - On `202`, navigate to the order page and poll with `refetchInterval: (q) => q.state.data?.status === 'PENDING' ? 1000 : false`; stop after 30s and show "still processing" with a manual refresh.
- **Order status** rendering uses an exhaustive `switch` over `PENDING | CONFIRMED | REJECTED | CANCELLED`, and maps `reject_reason` to user-facing text.
- **Errors:** every query/mutation renders loading, error (using `ApiError.code`), and empty states. No silent failures.
- **Accessibility:** jsx-a11y clean; every input has a label; buttons are `<button>`.

## Tests

Vitest + Testing Library for components and hooks; mock HTTP with MSW, never by mocking axios. At minimum: login flow, cart math, checkout idempotency key reuse, order polling stop conditions.
