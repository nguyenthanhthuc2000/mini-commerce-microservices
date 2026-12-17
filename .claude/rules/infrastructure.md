---
paths:
  - "docker-compose*.yml"
  - "infrastructure/**"
  - ".env.example"
  - "Makefile"
  - "**/Dockerfile"
---

# Infrastructure (Docker Compose, images, env)

## Docker Compose

- One compose file for the whole system; service names match directory names (`auth-service`, `order-service`, ...).
- Every container has a `healthcheck`. Application services use `depends_on: { <dep>: { condition: service_healthy } }`.
- Only the gateway (80, and the API docs on `127.0.0.1:8090`–`8094`), RabbitMQ management (15672), and RabbitMQ AMQP and Redis on `127.0.0.1` are published. Debug ports of application services (8001–8004) belong in `docker-compose.debug.yml` only, so the main file can be scaled. Databases are published for local debugging only and bound to `127.0.0.1`.
- Named volumes for MySQL, PostgreSQL, RabbitMQ data. `docker compose down -v` must give a clean slate.
- RabbitMQ loads `infrastructure/rabbitmq/definitions.json` (topology only) via `load_definitions` in `rabbitmq.conf`. The user comes from `.env`: RabbitMQ ignores `RABBITMQ_DEFAULT_USER` when definitions are loaded, so `entrypoint.sh` writes it into a second definitions file. Never commit a user or password.
- `secrets/jwt/` is mounted read-only: private key only into `auth-service`, public key into every service (Auth verifies tokens too, for `/api/auth/me`).
- `stop_grace_period: 30s` on the Go services: their graceful shutdown takes up to 20s and Docker's default is 10s.
- Every service must be deployable alone (`docker compose up -d --build --no-deps <service>`); follow the step order in `docs/architecture.md` §11.
- Services must scale horizontally (`--scale inventory-service=3`): no fixed `container_name`, no host port on scaled services.

## Images

- Multi-stage builds. Go: build with `CGO_ENABLED=0`, run on `gcr.io/distroless/static` or `alpine` as non-root. Laravel: composer install `--no-dev --optimize-autoloader` in production image; php-fpm + web server or Octane. Frontend: build with Node, serve `dist/` from Nginx.
- No secrets in images or build args. `.dockerignore` excludes `vendor/`, `node_modules/`, `.env`, `secrets/`.
- Pin base image versions (no `latest`).

## Environment

- Every variable used anywhere appears in `.env.example` with a safe placeholder and a one-line comment.
- Real `.env` and `secrets/` are gitignored.
- Variable names are prefixed per service when not shared (`ORDER_DB_DSN`, `INVENTORY_DB_DSN`, ...).

## Makefile

Targets stay thin wrappers: `up`, `docs`, `down`, `logs`, `status`, `lint` (includes `lint-openapi`), `test`, `test-integration`, `test-last-item`, `test-load`, `migrate`, `seed`, `reset` (`down -v`, then `up` and `seed`). `test` runs the Go suites with `-race -tags=integration`; `test-integration` is the end-to-end suite. Each target prints what it runs and fails on the first error.
