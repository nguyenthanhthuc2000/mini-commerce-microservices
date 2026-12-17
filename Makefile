GO_SERVICES      := order-service inventory-service
LARAVEL_SERVICES := auth-service product-service

# Runs a command in every service directory that already exists, stopping at the first failure.
# $(1) = service names, $(2) = file that marks a service as present, $(3) = command
define in_services
	@set -e; for s in $(1); do \
	  if [ -f services/$$s/$(2) ]; then echo "==> $$s: $(3)"; (cd services/$$s && $(3)); \
	  else echo "==> $$s: not created yet, skipped"; fi; \
	done
endef

.PHONY: up docs down logs status migrate seed reset lint lint-openapi test test-integration test-last-item test-load

up:
	docker compose up -d --build --wait
	@$(MAKE) --no-print-directory docs

# Links to the API docs, with the ports in use
docs:
	@for s in 8090:All 8091:Auth 8092:Product 8093:Order 8094:Inventory; do \
	  address=$$(docker compose port gateway $${s%%:*}) || exit 1; \
	  printf 'API docs %-10s http://localhost:%s\n' "$${s#*:}" "$${address##*:}"; \
	done

down:
	docker compose down

logs:
	docker compose logs -f --tail=100

# Where events are waiting: outbox, queues, DLQ
status:
	./infrastructure/scripts/status.sh

migrate:
	docker compose run --rm auth-migrate
	docker compose run --rm product-migrate
	docker compose run --rm order-migrate
	docker compose run --rm inventory-migrate

# Demo accounts, products and stock
seed:
	./infrastructure/scripts/seed.sh

# Back to a fresh install: deletes every database, queue and cache, then runs up and seed again.
# All orders, accounts and stock changes made since are lost.
reset:
	docker compose down -v --remove-orphans
	$(MAKE) up
	$(MAKE) seed

# Validates services/*/openapi.yaml (served by Swagger UI at /docs/). Redocly runs in Docker.
lint-openapi:
	docker run --rm -v "$(CURDIR)":/spec:ro -w /spec redocly/cli:2.93.0 lint services/*/openapi.yaml

lint: lint-openapi
	cd tests/integration && golangci-lint run --build-tags=load ./...
	$(call in_services,$(GO_SERVICES),go.mod,golangci-lint run ./...)
	$(call in_services,$(LARAVEL_SERVICES),composer.json,composer lint)
	@if [ -f frontend/web-app/package.json ]; then set -ex; cd frontend/web-app; npm run lint; npm run typecheck; npm run format:check; \
	else echo "==> web-app: not created yet, skipped"; fi

# Go integration tests need Docker
test:
	$(call in_services,$(GO_SERVICES),go.mod,go test -race -tags=integration ./...)
	$(call in_services,$(LARAVEL_SERVICES),composer.json,php artisan test)
	@if [ -f frontend/web-app/package.json ]; then set -ex; cd frontend/web-app; npm test; \
	else echo "==> web-app: not created yet, skipped"; fi

# End-to-end tests against the running stack. They stop and start its containers.
test-integration: seed
	cd tests/integration && go test -count=1 -timeout 15m -v ./...

# 1000 concurrent orders for the last unit (docs/roadmap.md 5.1). k6 runs in Docker.
test-last-item: seed
	cd tests/integration && go test -count=1 -timeout 10m -v -tags=load -run '^TestLoad_LastItem$$' ./...

# The last item, its variants, 3 Inventory and 2 Order replicas, and deployments under load
test-load: seed
	cd tests/integration && go test -count=1 -timeout 20m -v -tags=load -run '^TestLoad_' ./...
