#!/bin/sh
# Demo data: accounts, catalog, and 100 units of every product that has no stock yet.
# Stock goes through the API so that every unit has a stock_adjustments row.
set -eu
cd "$(dirname "$0")/../.."

port="$(sed -n 's/^GATEWAY_PORT=//p' .env)"
api="http://localhost:${port:-80}/api"

docker compose exec -T auth-service php artisan db:seed --force
docker compose exec -T product-service php artisan db:seed --force

json() { docker compose exec -T product-service php -r "\$d = json_decode(stream_get_contents(STDIN), true); $1"; }

# --retry waits when the login rate limit is reached (429 with Retry-After), and when the gateway
# does not know the address of a new container yet (502 for up to 5 seconds)
token="$(curl -sSf --retry 4 -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","password":"password123"}' "$api/auth/login" | json 'echo $d["data"]["access_token"];')"
ids="$(curl -sSf --retry 4 "$api/products?per_page=50" | json 'echo implode(",", array_column($d["data"], "id"));')"
empty="$(curl -sSf --retry 4 "$api/inventory/stocks?product_ids=$ids" |
  json 'foreach ($d["data"] as $s) { if ($s["available_quantity"] === 0) { echo $s["product_id"], "\n"; } }')"

for id in $empty; do
  curl -sSf -o /dev/null -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    -d '{"delta":100,"reason":"Demo stock"}' "$api/inventory/stocks/$id/adjustments"
  echo "Product $id: +100"
done
