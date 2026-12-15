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

.PHONY: up down logs migrate seed lint test

up:
	docker compose up -d --build --wait

down:
	docker compose down

logs:
	docker compose logs -f --tail=100

migrate:
	docker compose run --rm auth-migrate
	docker compose run --rm product-migrate
	docker compose run --rm order-migrate
	docker compose run --rm inventory-migrate

# Demo accounts, products and stock
seed:
	./infrastructure/scripts/seed.sh

lint:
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
