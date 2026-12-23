#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
case "${1:-run}" in run|env) ;; *) echo 'Usage: scripts/local.sh [run|env]' >&2; exit 2 ;; esac
umask 077
docker compose up -d --wait db
port="$(docker compose port db 5432 | head -n1 | cut -d: -f2)"
password="$(docker compose exec -T db cat /run/db-key/password)"
export DATABASE_URL="postgres://orders:$password@127.0.0.1:$port/orders?sslmode=disable"
export JWT_SECRET="$(openssl rand -hex 32)"
export AUTH_LOGIN="${AUTH_LOGIN:-student}"
if [[ -z "${AUTH_PASSWORD_HASH:-}" ]]; then
    AUTH_PASSWORD_HASH="$(printf '%s\n' "${DEMO_PASSWORD:-workshop-2026}" | go run ./app/cmd/hash)"
    export AUTH_PASSWORD_HASH
fi
export HTTP_ADDR="${HTTP_ADDR:-127.0.0.1:18080}"
export GRPC_ADDR="${GRPC_ADDR:-127.0.0.1:19090}"
go run ./app/cmd/migrate up
if [[ "${1:-run}" == env ]]; then
    mkdir -p .vscode
    temp="$(mktemp .vscode/run.XXXXXX)"
    trap 'rm -f "$temp"' EXIT
    for name in DATABASE_URL JWT_SECRET AUTH_LOGIN AUTH_PASSWORD_HASH HTTP_ADDR GRPC_ADDR; do
        [[ "${!name}" != *$'\n'* && "${!name}" != *$'\r'* ]] || exit 1
        printf '%s=%s\n' "$name" "${!name}" >> "$temp"
    done
    mv -f "$temp" .vscode/api.env
    echo "VS Code env ready. HTTP $HTTP_ADDR, gRPC $GRPC_ADDR"
else
    exec go run ./app
fi
