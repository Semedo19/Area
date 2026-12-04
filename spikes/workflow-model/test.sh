#!/usr/bin/env bash
# Applique schema.sql puis cases.sql sur un PostgreSQL 17 jetable. Code de sortie non nul si un cas échoue.
set -euo pipefail
cd "$(dirname "$0")"

name=workflow-model-poc
docker run -d --rm --name "$name" -e POSTGRES_HOST_AUTH_METHOD=trust postgres:17-alpine >/dev/null
trap 'docker stop "$name" >/dev/null' EXIT

# Pendant l'initialisation, le serveur n'écoute que sur le socket local : attendre le TCP évite un faux départ.
until docker exec "$name" pg_isready -h 127.0.0.1 -U postgres -q; do sleep 1; done

psql() { docker exec -i "$name" psql -h 127.0.0.1 -U postgres -q -v ON_ERROR_STOP=1 "$@"; }
psql < schema.sql
psql < cases.sql
echo "Tous les cas se comportent comme annoncé."
