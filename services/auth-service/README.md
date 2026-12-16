# Auth Service

Registers users, logs them in and issues RS256 JWTs. The only service that holds the private key.
Rules: `.claude/rules/laravel-services.md`, `.claude/rules/auth-service.md`. API: `docs/api-contracts.md` §3.

| Variable | Default | Meaning |
|---|---|---|
| `APP_ENV` | `production` | `local` also allows demo data and `load-test:tokens` |
| `DB_HOST`, `DB_PORT`, `DB_DATABASE`, `DB_USERNAME`, `DB_PASSWORD` | | MySQL `auth_db` |
| `JWT_PRIVATE_KEY_PATH`, `JWT_PUBLIC_KEY_PATH` | required | Key pair; the public key verifies tokens for `/api/auth/me` |
| `CACHE_STORE` | `file` | Rate limiter counters. Use `redis` (with `REDIS_HOST`) when running several replicas |
| `LOGIN_LIMIT_PER_IP`, `LOGIN_LIMIT_PER_EMAIL` | 30, 5 | Attempts per minute |
| `REGISTER_LIMIT_PER_IP`, `REGISTER_LIMIT_PER_EMAIL` | 10, 5 | Attempts per minute |

Needs PHP 8.3 with `pdo_mysql`. Tests use a disposable MySQL 8:

```bash
composer install
docker run -d --name mc-test-auth-mysql -p 127.0.0.1:33061:3306 --tmpfs /var/lib/mysql \
  -e MYSQL_ROOT_PASSWORD=test -e MYSQL_DATABASE=test mysql:8.4
composer lint && php artisan test
```

In the container: `php artisan migrate --force` (add `--seed` locally for `admin@example.com` and
`user1@example.com` to `user100@example.com`, password `password123`).
