#!/bin/sh
# Runs before the server starts. Migrations run separately: php artisan migrate --force
set -e

for name in JWT_PRIVATE_KEY_PATH JWT_PUBLIC_KEY_PATH; do
  eval "path=\${$name:-}"
  if [ ! -r "$path" ]; then
    echo "$name must point to a readable key file (got: '$path')" >&2
    exit 1
  fi
done

cd /var/www/html
php artisan package:discover --quiet
php artisan config:cache --quiet
php artisan route:cache --quiet
