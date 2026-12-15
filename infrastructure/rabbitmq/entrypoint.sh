#!/bin/sh
# RabbitMQ skips RABBITMQ_DEFAULT_USER when definitions are loaded at boot. Committing a user in
# definitions.json would commit a password, so the user is written from the environment instead.
set -eu

case "$COMMERCE_RABBITMQ_USER$COMMERCE_RABBITMQ_PASSWORD" in
  *[\"\\]*) echo 'RABBITMQ_USER and RABBITMQ_PASSWORD must not contain " or \' >&2; exit 1 ;;
esac

cat > /etc/rabbitmq/definitions.d/users.json <<JSON
{
  "vhosts": [{ "name": "/" }],
  "users": [{ "name": "$COMMERCE_RABBITMQ_USER", "password": "$COMMERCE_RABBITMQ_PASSWORD", "tags": ["administrator"] }],
  "permissions": [{ "user": "$COMMERCE_RABBITMQ_USER", "vhost": "/", "configure": ".*", "write": ".*", "read": ".*" }]
}
JSON
chown -R rabbitmq:rabbitmq /etc/rabbitmq/definitions.d/users.json
chmod 600 /etc/rabbitmq/definitions.d/users.json

exec docker-entrypoint.sh "$@"
