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
- Correlation ID: `map $http_x_correlation_id $correlation_id { default $http_x_correlation_id; "" $request_id; }`, forwarded as `X-Correlation-ID` and added to the response with `add_header X-Correlation-ID $correlation_id always;`.
- Forward `X-Forwarded-For`, `X-Forwarded-Proto`, `Host`. Strip nothing the services need (`Authorization`, `Idempotency-Key`).
- Timeouts: `proxy_connect_timeout 2s`, `proxy_read_timeout 10s`. A slow upstream must produce `504`, not a hung client.
- `worker_connections 4096`; `client_max_body_size 1m`.
- JSON access log including `correlation_id`, upstream, status, and `request_time`. Never log the `Authorization` header.
- Frontend: in production mode serve the built `dist/` with SPA fallback (`try_files $uri /index.html`); in dev, proxy to Vite on 5173.
- Error pages for 502/503/504 under `/api/` return the JSON error envelope (`SERVICE_UNAVAILABLE`), not HTML.
