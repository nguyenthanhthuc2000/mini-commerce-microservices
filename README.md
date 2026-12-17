# Mini Commerce Microservices

A mini e-commerce system built as microservices to practice sagas over RabbitMQ, the Transactional Outbox, idempotency, and preventing overselling.

**Stack:** React + TypeScript · Laravel · Go + Gin · MySQL · PostgreSQL · RabbitMQ · Redis · Nginx · Docker Compose

## Documentation

| File | Contents |
|---|---|
| [docs/architecture.md](docs/architecture.md) | Components, business flows, correctness mechanisms, security, failure scenarios, deploying one service |
| [docs/database-schema.md](docs/database-schema.md) | Schema per database, constraints, invariants |
| [docs/api-contracts.md](docs/api-contracts.md) | REST API, request/response conventions, error codes |
| `services/*/openapi.yaml` | OpenAPI spec of each service, browsable at http://localhost:8090 |
| [docs/event-contracts.md](docs/event-contracts.md) | Events, RabbitMQ topology, retry/DLQ, consumer rules |
| [docs/roadmap.md](docs/roadmap.md) | 14-day plan split into steps, test scenarios, Definition of Done |
| [docs/payment-phase.md](docs/payment-phase.md) | Phase 2 design: online payments, refunds, webhooks (planned) |
| [docs/coding-standards.md](docs/coding-standards.md) | Linting, formatting, scaffolding without losing config |
| [REVIEW.md](REVIEW.md) | Review checklist |
| [CLAUDE.md](CLAUDE.md) | Rules for Claude Code; per-component rules in `.claude/rules/`, skills in `.claude/skills/` |

## Overview

```mermaid
flowchart LR
    FE[React] --> GW[Nginx]
    GW --> AUTH[Auth<br/>Laravel + MySQL]
    GW --> PRODUCT[Product<br/>Laravel + MySQL]
    GW --> ORDER[Order<br/>Go + PostgreSQL]
    GW --> INVENTORY[Inventory<br/>Go + PostgreSQL]
    ORDER -->|REST: product prices| PRODUCT
    ORDER <-->|events| MQ[RabbitMQ]
    INVENTORY <-->|events| MQ
```

Placing an order is asynchronous:

1. `POST /api/orders` fetches prices from Product, stores a `PENDING` order plus an `order.created` event in the outbox, and returns `202`.
2. Inventory consumes `order.created`, reserves stock in one transaction, and emits `inventory.reserved` or `inventory.reservation_failed`.
3. Order consumes the result and moves to `CONFIRMED` or `REJECTED`. The frontend polls for the status. Orders are cash on delivery, so there is no payment step.

Details in [docs/architecture.md](docs/architecture.md#5-business-flows).

## Repository structure

```text
mini-commerce-microservices/
├── frontend/
│   └── web-app/              # React + TypeScript
├── services/
│   ├── auth-service/         # Laravel + MySQL
│   ├── product-service/      # Laravel + MySQL
│   ├── order-service/        # Go + PostgreSQL
│   └── inventory-service/    # Go + PostgreSQL
├── infrastructure/
│   ├── nginx/
│   ├── mysql/
│   ├── postgres/
│   ├── rabbitmq/             # definitions.json: exchange, queues, retry, DLQ
│   └── scripts/              # seed.sh, status.sh
├── contracts/
│   └── events/               # one JSON sample per event version, used by contract tests
├── docs/
├── tests/
│   ├── integration/          # end-to-end and load tests of the running stack (Go)
│   ├── load/                 # k6 script
│   └── manual/               # walkthrough.http for the VS Code REST Client
├── secrets/                  # JWT keys, gitignored
├── .claude/
│   ├── rules/                # per-component rules for Claude Code
│   └── skills/               # add-event, db-migration, verify-consistency, review-architecture
├── .editorconfig
├── .golangci.yml             # shared Go lint config
├── pint.json                 # shared PHP format config
├── phpstan.base.neon         # shared PHPStan config
├── CLAUDE.md
├── REVIEW.md
├── docker-compose.yml
├── .env.example
├── .gitignore
└── README.md
```

Go services share one layout:

```text
cmd/api/                 # main, wiring, graceful shutdown
internal/
  config/
  handler/               # HTTP (Gin)
  consumer/              # RabbitMQ consumers
  messaging/             # AMQP connection, publisher, envelope
  outbox/                # outbox relay
  service/               # business logic
  repository/            # plain SQL with pgx
  model/
  middleware/            # JWT, correlation ID, logging
migrations/
tests/
```

## Local ports

| Service | Port |
|---|---:|
| Nginx (gateway) | 80 |
| API docs: all services / Auth / Product / Order / Inventory | 8090 / 8091 / 8092 / 8093 / 8094 |
| React (dev) | 5173 |
| Auth | 8001 |
| Product | 8002 |
| Order | 8003 |
| Inventory | 8004 |
| MySQL | 3306 |
| PostgreSQL | 5432 |
| RabbitMQ AMQP / Management | 5672 / 15672 |
| Redis | 6379 |

Every infrastructure port can be changed in `.env` (for example `POSTGRES_PORT`) when another program already uses it; databases, RabbitMQ, Redis and the API docs listen on `127.0.0.1` only.

Ports 8001–8004 are for direct debugging only and are published by `docker-compose.debug.yml`, not by the main file, because a fixed host port prevents `--scale`:

```bash
docker compose -f docker-compose.yml -f docker-compose.debug.yml up -d   # with debug ports
docker compose up -d --scale inventory-service=3                         # scaling, without them
```

 Inside the Docker network, services call each other by service name (`http://product-service:8000`), never `localhost`.

## Running

Needs Docker. The tests also need Go 1.27, golangci-lint, PHP 8.3 with Composer, and Node.

```bash
cp .env.example .env
./infrastructure/scripts/generate-jwt-keys.sh
make up      # builds the images, runs the migrations, waits until everything is healthy
make seed    # demo accounts, products and 100 units of each product
make docs    # links to the API docs of each service
```

`make reset` puts the system back in this state: it deletes every database, queue and cache (all orders, new accounts and stock changes are lost), then runs `make up` and `make seed` again.

Open http://localhost and log in as `user1@example.com` (up to `user100`) or `admin@example.com`, password `password123`. The admin manages products, stock and orders at http://localhost/admin. The API docs of every service are at http://localhost:8090 (Swagger UI, with a selector for the service), and each service has a port of its own: `make docs` prints the links. To try an endpoint, log in with `POST /api/auth/login`, press **Authorize** and paste `data.access_token`. Each port keeps its own token. The login form already contains a demo account; `DEMO_LOGIN=false` in `.env` and a rebuild of `web-app` turn that off.

## Testing

These run against the running stack and stop and start its containers. Each test creates its own products, so they can be repeated without cleaning up:

```bash
make test-integration   # end-to-end: orders, duplicates, outages of every dependency (about 5 minutes)
make test-last-item     # 1000 concurrent orders, stock of 1
make test-load          # the same with restarts, 3 + 2 replicas, and deployments under load
```

`make lint` and `make test` check each service alone. Before the first run, install the dependencies (`composer install` in `services/auth-service` and `services/product-service`, `npm install` in `frontend/web-app`) and start the MySQL server each Laravel service needs for its tests, see the READMEs in `services/`.

## Debugging

```bash
make status             # unhealthy containers, unpublished outbox events, queue and DLQ sizes
make logs               # follow every service
docker compose logs | grep <correlation id>   # one order through the gateway, Order and Inventory
```

Every response carries its id in the `X-Correlation-ID` header, and events keep it. The RabbitMQ UI is at http://localhost:15672 with the user from `.env`.
