#!/bin/sh
# Creates the RS256 key pair used to sign and verify JWTs.
# Usage: generate-jwt-keys.sh [--force]   (--force replaces existing keys and logs everyone out)
set -eu

dir="$(cd "$(dirname "$0")/../.." && pwd)/secrets/jwt"

if [ -f "$dir/private.pem" ] && [ "${1:-}" != "--force" ]; then
  echo "Keys already exist in $dir (use --force to replace them)"
  exit 0
fi

mkdir -p "$dir"
# The directory is private on the host. The files are world-readable because containers
# mount them and run as a different, non-root user.
chmod 700 "$dir"
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$dir/private.pem" 2>/dev/null
openssl pkey -in "$dir/private.pem" -pubout -out "$dir/public.pem"
chmod 644 "$dir/private.pem" "$dir/public.pem"
echo "Created $dir/private.pem and $dir/public.pem"
