#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

mode="${1:-}"
case "$mode" in
  shared) db=db ;;
  separate) db=db-workflows ;;
  *) echo "usage: ./test.sh shared|separate"; exit 1 ;;
esac

dc() { docker compose -f "compose.$mode.yml" "$@"; }
C=http://127.0.0.1:18081
W=http://127.0.0.1:18082
call() { echo "\$ $1 ${2#http://127.0.0.1:}"; curl -sS -m 5 -w '  -> HTTP %{http_code} en %{time_total} s\n' -X "$1" "$2" || true; }
new_user() { curl -fsS -X POST "$C/users" | grep -o '[0-9]*'; }

trap 'dc down -v >/dev/null 2>&1' EXIT
dc down -v >/dev/null 2>&1
dc up -d --build --wait --quiet-pull >/dev/null 2>&1
until curl -fs "$C/health" >/dev/null && curl -fs "$W/health" >/dev/null; do sleep 0.5; done

echo "=== Mode : $mode"
echo "Conteneurs : $(dc ps -q | wc -l)"
docker stats --no-stream --format '{{.Name}} {{.MemUsage}}' $(dc ps -q)

echo; echo "--- 1. Supprimer un utilisateur"
u=$(new_user)
call POST "$W/users/$u/workflows"
call DELETE "$C/users/$u"
call GET "$W/users/$u/workflows"

echo; echo "--- 2. Désactiver un utilisateur"
u=$(new_user)
call POST "$W/users/$u/run"
call POST "$C/users/$u/disable"
call POST "$W/users/$u/run"

echo; echo "--- 3. Arrêter le service workflows, puis supprimer un utilisateur"
u=$(new_user)
call POST "$W/users/$u/workflows"
dc stop workflows >/dev/null 2>&1
call DELETE "$C/users/$u"
dc start workflows >/dev/null 2>&1
until curl -fs "$W/health" >/dev/null; do sleep 0.5; done
call GET "$W/users/$u/workflows"

echo; echo "--- 4. Arrêter la base $db"
dc stop "$db" >/dev/null 2>&1
call GET "$C/health"
call GET "$W/health"
dc start "$db" >/dev/null 2>&1
until curl -fs "$W/health" >/dev/null && curl -fs "$C/health" >/dev/null; do sleep 0.5; done
echo "après redémarrage de la base :"
call GET "$C/health"
call GET "$W/health"

if [ "$mode" = shared ]; then
  echo; echo "--- 5. Lire les jetons"
  for role in workflows comptes connecteurs; do
    echo "rôle $role :"
    dc exec -T db psql -U "$role" -d area -c 'SELECT count(*) FROM tokens' 2>&1 || true
  done
fi
