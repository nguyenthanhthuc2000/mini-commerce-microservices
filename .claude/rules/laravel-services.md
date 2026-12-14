---
paths:
  - "services/auth-service/**"
  - "services/product-service/**"
---

# Laravel services (shared)

Applies to Auth and Product. Service-specific rules: `auth-service.md`, `product-service.md`.

## Structure

```
app/Http/Controllers/Api/    # thin: authorize, call action/service, return Resource
app/Http/Requests/           # one Form Request per write endpoint
app/Http/Resources/          # one API Resource per model shape
app/Http/Middleware/         # JWT verification, correlation ID
app/Actions/ or app/Services/  # business logic
app/Models/
app/Exceptions/              # domain exceptions mapped to error codes
routes/api.php               # public routes under /api
routes/internal.php          # /internal routes (Product only), no auth, Docker network only
```

## Rules

- `declare(strict_types=1);` in every PHP file. Typed properties, parameters and return types everywhere.
- **Validation** only in Form Requests. Controllers never call `$request->validate()` or read `$request->input()` for unvalidated fields; use `$request->validated()`.
- **Responses** only through API Resources wrapped in `{ "data": ... }`. Pagination returns `{ data, meta: { page, per_page, total } }` exactly as in `docs/api-contracts.md` §1.2, not Laravel's default `links`/`meta` shape.
- **Errors:** a single exception renderer in `bootstrap/app.php` produces `{ "error": { code, message, details } }` for every API error, including validation (`VALIDATION_ERROR`, field errors in `details`), 401, 403, 404 and 500. Never leak stack traces or SQL.
- **Config:** `env()` only inside `config/*.php`; code reads `config(...)`.
- **Money:** `int` in PHP, `unsignedBigInteger` in migrations, `'integer'` cast on models. Never float/decimal.
- **Queries:** eager-load relations used by Resources (no N+1). Paginate every list; cap `per_page` at 100.
- **Mass assignment:** explicit `$fillable`; never `$guarded = []`.
- **Logging:** JSON formatter on the default channel; include `correlation_id` from the `X-Correlation-ID` header via a middleware that adds it to the log context. Never log passwords or tokens.
- **Octane-safe:** no static/singleton state that holds request data.
- **Runtime:** php-fpm + web server or Octane in Docker; never `php artisan serve`.

## JWT verification (both services)

- Middleware verifies RS256 with the public key from `config('jwt.public_key_path')`; checks `iss = auth-service`, `aud = mini-commerce`, `exp`, with ≤ 30s leeway.
- On success, set the user id and role on the request (no DB lookup in Product).
- Admin routes use a `role:ADMIN` middleware → `403 FORBIDDEN` otherwise.

## Tests

PHPUnit feature tests per endpoint: happy path, validation error shape, 401/403, and the error envelope. Use `RefreshDatabase` against MySQL (not SQLite) so constraints behave as in production.
