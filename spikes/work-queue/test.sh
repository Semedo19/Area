#!/usr/bin/env bash
# Scénario de la question M1 (docs/architecture/questions/thiago.md), qui est aussi la démo d'ENG-ASYNC :
#   1. arrêter le worker ; 2. mettre N runs en file ; 3. relancer le worker ; 4. compter les runs perdus et doublons ;
#   5. tuer le worker en plein run, le relancer, et regarder ce que deviennent les runs interrompus ;
#   6. arrêter le worker (SIGTERM) en plein run, sans le relancer : les runs en cours doivent finir avant l'arrêt.
# Usage : ./test.sh      (N et TIMEOUT se règlent par variable d'environnement)
set -euo pipefail
cd "$(dirname "$0")"

[ -f .env ] || { echo "fichier .env manquant : cp .env.example .env"; exit 1; }

N="${N:-20}"
TIMEOUT="${TIMEOUT:-120}"

dc() { docker compose "$@"; }
sql() { dc exec -T db psql -U postgres -tAc "$1"; }

# Runs créés après l'identifiant $1.
pending() { sql "SELECT count(*) FROM runs WHERE id > $1 AND executions = 0"; }
report() {
  sql "SELECT count(*) FILTER (WHERE executions = 0) || ' perdus, '
           || count(*) FILTER (WHERE executions > 1) || ' exécutés deux fois, '
           || count(*) FILTER (WHERE started_count > 1) || ' repris, sur '
           || count(*) || ' runs'
       FROM runs WHERE id > $1" | sed 's/^/    /'
}
# Attend que tous les runs créés après $1 soient allés au bout, au plus TIMEOUT secondes.
wait_done() {
  local t=0
  while [ "$(pending "$1")" != 0 ] && [ "$t" -lt "$TIMEOUT" ]; do sleep 1; t=$((t + 1)); done
  echo "    attente : $t s (limite $TIMEOUT s)"
}
last_id() { sql "SELECT coalesce(max(id), 0) FROM runs"; }

trap 'dc down -v >/dev/null 2>&1' EXIT
dc down -v >/dev/null 2>&1 || true
if ! dc up -d --build --wait db worker; then
  echo "le démarrage a échoué, journal du worker :"; dc logs worker | tail -20; exit 1
fi

echo "=== File : River (PostgreSQL)"
echo "Conteneurs : $(dc ps -q | wc -l)"
docker stats --no-stream --format '{{.Name}} {{.MemUsage}}' $(dc ps -q)

echo; echo "--- 1. Arrêter le worker"
dc stop worker >/dev/null

echo; echo "--- 2. Mettre $N runs en file"
since=$(last_id)
dc run --rm producer producer "$N"
echo "    runs en attente : $(pending "$since")"

echo; echo "--- 3. Relancer le worker"
dc start worker >/dev/null
wait_done "$since"

echo; echo "--- 4. Compter"
report "$since"

echo; echo "--- 5. Tuer le worker en plein run, puis le relancer"
since=$(last_id)
dc run --rm producer producer 4
sleep 1
echo "    runs en cours au moment de l'arrêt : $(sql "SELECT count(*) FROM runs WHERE id > $since AND started_count > 0 AND executions = 0")"
dc kill worker >/dev/null
dc start worker >/dev/null
wait_done "$since"
report "$since"

echo; echo "--- 6. Arrêter le worker proprement en plein run, sans le relancer"
since=$(last_id)
dc run --rm producer producer 4
sleep 1
echo "    runs en cours au moment de l'arrêt : $(sql "SELECT count(*) FROM runs WHERE id > $since AND started_count > 0 AND executions = 0")"
# docker compose stop envoie SIGTERM, puis SIGKILL au bout de 10 s si le worker n'est pas sorti.
start=$(date +%s)
dc stop worker >/dev/null
echo "    durée de l'arrêt : $(( $(date +%s) - start )) s"
echo "    dernière ligne du worker : $(dc logs --no-log-prefix worker | tail -1)"
report "$since"
