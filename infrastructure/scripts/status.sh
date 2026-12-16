#!/bin/sh
# Shows where events are waiting: outbox tables, queues, and dead-letter queues.
set -eu
cd "$(dirname "$0")/../.."

sql() { docker compose exec -T postgres psql -U postgres -d "$1" -Atc "$2"; }

echo "Containers that are not healthy:"
# The *-migrate containers run once and exit with 0
docker compose ps -a --format '{{.Service}} {{.Status}}' |
  awk '!/\(healthy\)/ && !/-migrate Exited \(0\)/ { print "  " $0; n++ } END { if (!n) print "  none" }'

echo "Unpublished outbox events (failed at least once):"
for db in order_db inventory_db; do
  echo "  $db: $(sql $db "SELECT count(*) || ' (' || count(*) FILTER (WHERE attempts > 0) || ')' FROM outbox_events WHERE published_at IS NULL" || echo unavailable)"
done

echo "PENDING orders: $(sql order_db "SELECT count(*) FROM orders WHERE status = 'PENDING'" || echo unavailable)"

echo "Messages per queue:"
(docker compose exec -T rabbitmq rabbitmqctl -q list_queues name messages consumers || echo unavailable) |
  awk '{ printf "  %-32s %-10s %s\n", $1, $2, $3 }'
