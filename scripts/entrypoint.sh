#!/bin/sh
set -eu
if [ -z "${JWT_SECRET:-}" ] && [ -f /run/keys/jwt ]; then
    export JWT_SECRET="$(cat /run/keys/jwt)"
fi
if [ -z "${DATABASE_URL:-}" ] && [ -f /run/db-key/password ]; then
    export DATABASE_URL="postgres://orders:$(cat /run/db-key/password)@db:5432/orders?sslmode=disable"
fi
exec "$@"
