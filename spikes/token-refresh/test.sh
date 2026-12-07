#!/usr/bin/env bash
# Lance le PoC du renouvellement des jetons délégués : PostgreSQL 17 et Go 1.27 dans des conteneurs jetables.
# Code de sortie non nul si un scénario ne se comporte pas comme annoncé.
set -euo pipefail
cd "$(dirname "$0")"

net=token-refresh-poc
db=token-refresh-poc-db
cleanup() {
  docker stop "$db" >/dev/null 2>&1 || true
  docker network rm "$net" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker network create "$net" >/dev/null
docker run -d --rm --name "$db" --network "$net" -e POSTGRES_HOST_AUTH_METHOD=trust postgres:17-alpine >/dev/null
# Pendant l'initialisation, le serveur n'écoute que sur le socket local : attendre le TCP évite un faux départ.
until docker exec "$db" pg_isready -h 127.0.0.1 -U postgres -q; do sleep 1; done

docker run --rm --network "$net" -v "$PWD":/src:ro -w /src \
  -e DATABASE_URL="postgres://postgres@$db:5432/postgres?sslmode=disable" \
  golang:1.27-alpine go run .
