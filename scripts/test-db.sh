#!/bin/bash
set -euo pipefail
if [ "$#" -eq 0 ]; then
    set -- go test -count=1 -race -v -timeout 90s ./...
fi
password="$(openssl rand -hex 18)"
container="$(docker run --rm -d -e POSTGRES_PASSWORD="$password" -e POSTGRES_DB=orders_test -p 127.0.0.1::5432 postgres:17-alpine)"
cleanup() { docker stop -t 2 "$container" >/dev/null || true; }
trap cleanup EXIT
for i in {1..60}; do
    if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres -d orders_test >/dev/null 2>&1; then break; fi
    sleep .5
done
docker exec "$container" pg_isready -h 127.0.0.1 -U postgres -d orders_test
port="$(docker port "$container" 5432/tcp | head -n1 | cut -d: -f2)"
export TEST_DATABASE_URL="postgres://postgres:$password@127.0.0.1:$port/orders_test?sslmode=disable"
"$@"
