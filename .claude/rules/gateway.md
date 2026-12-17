---
paths:
  - "infrastructure/nginx/**"
---

# API Gateway (Nginx)

Routing table: `docs/api-contracts.md` §2.

## Rules

- The gateway routes and protects; it contains no business logic and does not validate JWTs (services do).
- `location /internal/ { return 404; }` must exist and come before any generic location. Never proxy `/internal/` paths.
- Upstreams use Docker service names and internal ports, with `keepalive 32` and `proxy_http_version 1.1` + `proxy_set_header Connection ""`.
- Re-resolve upstream names so a redeployed or scaled service does not cause `502`: `resolver 127.0.0.11 valid=5s;`, and in each upstream a `zone` plus `server <name>:<port> resolve;` (open-source Nginx ≥ 1.27.3).
- Correlation ID: `map $http_x_correlation_id $correlation_id { default $request_id; "~^[A-Za-z0-9._-]{1,64}$" $http_x_correlation_id; }` (a missing or invalid value is replaced: the column is `VARCHAR(64)` and the value is logged), forwarded as `X-Correlation-ID` and added to the response with `add_header X-Correlation-ID $correlation_id always;`.
- Forward `X-Forwarded-For`, `X-Forwarded-Proto`, `Host`. Strip nothing the services need (`Authorization`, `Idempotency-Key`).
- Timeouts: `proxy_connect_timeout 2s`, `proxy_read_timeout 10s`. A slow upstream must produce `504`, not a hung client.
- `worker_connections 4096`; `client_max_body_size 1m`.
- JSON access log including `correlation_id`, upstream, status, and `request_time`. Never log the `Authorization` header.
- Frontend: in production mode serve the built `dist/` with SPA fallback (`try_files $uri /index.html`); in dev, proxy to Vite on 5173.
- `/docs/` proxies to `api-docs` (Swagger UI with every service's `openapi.yaml`). Documenting an `/internal` endpoint there never means routing it. Ports 8090 (all) and 8091–8094 (one service each) serve the same docs and send `/api/` through the main server; add no routes there.
- Error pages for 502/503/504 under `/api/` return the JSON error envelope (`SERVICE_UNAVAILABLE`), not HTML.
