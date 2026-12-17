# Product Service

Categories, products and prices. Knows nothing about stock or orders.
Rules: `.claude/rules/laravel-services.md`, `.claude/rules/product-service.md`. API: `docs/api-contracts.md` §4.

| Variable | Default | Meaning |
|---|---|---|
| `APP_ENV` | `production` | |
| `DB_HOST`, `DB_PORT`, `DB_DATABASE`, `DB_USERNAME`, `DB_PASSWORD` | | MySQL `product_db` |
| `CACHE_STORE` | `file` | Public product list, cached for up to 60 seconds and dropped on every product write. Use `redis`, so that all replicas share it |
| `REDIS_HOST`, `REDIS_PORT` | `127.0.0.1`, `6379` | Used with `CACHE_STORE=redis`. When Redis is down, the list comes from MySQL |
| `JWT_PUBLIC_KEY_PATH` | required | Public key used to verify tokens |

Needs PHP 8.3 with `pdo_mysql`, and `redis` for `CACHE_STORE=redis`. Tests use a disposable MySQL 8:

```bash
composer install
docker run -d --name mc-test-product-mysql -p 127.0.0.1:33062:3306 --tmpfs /var/lib/mysql \
  -e MYSQL_ROOT_PASSWORD=test -e MYSQL_DATABASE=test mysql:8.4
composer lint && php artisan test
```

In the container: `php artisan migrate --force --seed`.
