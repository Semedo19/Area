#!/usr/bin/env bash
# Scénarios du PoC de l'ADR 0013 (sémantique d'échec d'un nœud). Chaque run a trois réactions r1 → r2 → r3 ; les
# pannes sont programmées sur r2. Pour chaque run, le script affiche :
#   - le statut du run, puis chaque étape (statut, nombre d'essais, code d'erreur, salon réellement utilisé) ;
#   - les effets réellement produits par le faux service, par nœud : un nombre > 1 est un doublon ;
#   - pour r2, le résultat de chaque essai et le délai depuis l'essai précédent.
# Usage : ./test.sh
set -euo pipefail
cd "$(dirname "$0")"

[ -f .env ] || { echo "fichier .env manquant : cp .env.example .env"; exit 1; }
TIMEOUT="${TIMEOUT:-60}"

dc() { docker compose "$@"; }
sql() { dc exec -T db psql -U postgres -tAqc "$1"; }
# Les messages de Docker Compose sont filtrés ; les erreurs de cli restent visibles.
cli() { dc run --rm -T cli cli "$@" 2>&1 | { grep -v -E "^ *(Container|Network|Volume) " || true; }; }

new_wf() { sql "SELECT poc_new_workflow('${1:-general}', '${2:-process}')"; }
script() { sql "INSERT INTO fake_script VALUES ('r2', '{$1}')
                ON CONFLICT (node_id) DO UPDATE SET outcomes = EXCLUDED.outcomes"; }
no_script() { sql "DELETE FROM fake_script"; }
status() { sql "SELECT status FROM runs WHERE id = $1"; }

# Attend que le run $1 prenne un des statuts de la liste $2 (ex. "succeeded|failed").
wait_status() {
  local t=0
  until [[ "$(status "$1")" =~ ^($2)$ ]] || [ "$t" -ge "$TIMEOUT" ]; do sleep 1; t=$((t + 1)); done
}

show() {
  echo "    run $1 : $(status "$1")"
  sql "SELECT '      ' || node_id || ' ' || status || ', ' || attempts || ' essai(s)'
              || coalesce(', ' || error_code, '') || coalesce(', salon ' || (input->>'channel'), '')
       FROM steps WHERE run_id = $1 ORDER BY node_id"
  echo "      effets : $(sql "SELECT coalesce(string_agg(node_id || '=' || n, ' '), 'aucun')
       FROM (SELECT node_id, count(*) n FROM fake_effects WHERE run_id = $1 GROUP BY node_id ORDER BY node_id) e")"
  echo "      essais de r2 : $(sql "SELECT string_agg(result || coalesce(' (+' || round(d, 1) || ' s)', ''),
       ' → ' ORDER BY at) FROM (SELECT result, at, extract(epoch FROM at - lag(at) OVER (ORDER BY at)) d
       FROM attempts WHERE run_id = $1 AND node_id = 'r2') a")"
}

trap 'dc down -v >/dev/null 2>&1' EXIT
dc down -v >/dev/null 2>&1 || true
if ! dc up -d --build --wait db connector worker; then
  echo "le démarrage a échoué :"; dc logs worker connector | tail -20; exit 1
fi
echo "Politique : $(grep RETRY_MAX_ATTEMPTS .env) essais par run, $(grep RETRY_BASE_DELAY .env) puis doublé"

echo; echo "=== 1. Panne temporaire de r2 (503, deux fois), puis rétablissement"
script "503,503"; wf=$(new_wf); run=$(cli enqueue "$wf"); wait_status "$run" "succeeded|failed"; show "$run"
no_script

echo; echo "=== 2. Erreur définitive sur r2 : salon supprimé (404)"
wf=$(new_wf deleted); run=$(cli enqueue "$wf"); wait_status "$run" "succeeded|failed"; show "$run"

echo; echo "=== 3. Le connecteur classe un 403 : limite de requêtes (temporaire) ou refus (définitif)"
script "403rl"; wf=$(new_wf); run=$(cli enqueue "$wf"); wait_status "$run" "succeeded|failed"; show "$run"
script "403"; wf=$(new_wf); run=$(cli enqueue "$wf"); wait_status "$run" "succeeded|failed"; show "$run"
no_script

echo; echo "=== 4. Budget épuisé (503 à chaque essai), cause supprimée, rejeu"
script "503,503,503,503,503,503"; wf=$(new_wf); run=$(cli enqueue "$wf")
wait_status "$run" "succeeded|failed"; show "$run"
no_script
echo "    rejeu : $(cli replay "$run")"; wait_status "$run" "succeeded|failed"; show "$run"

echo; echo "=== 5. Rejeu après correction du workflow (salon supprimé remplacé)"
wf=$(new_wf deleted); run=$(cli enqueue "$wf"); wait_status "$run" "succeeded|failed"; show "$run"
sql "UPDATE workflows SET active = false WHERE id = $wf"
echo "    rejeu, workflow désactivé : $(cli replay "$run")"
sql "UPDATE nodes SET params = jsonb_set(params, '{channel}', '\"general\"') WHERE workflow_id = $wf AND id = 'r2'"
sql "UPDATE workflows SET active = true WHERE id = $wf"
echo "    rejeu, workflow corrigé et réactivé : $(cli replay "$run")"; wait_status "$run" "succeeded|failed"
show "$run"
echo "  --- 5b. le nœud en échec a été supprimé"
wf=$(new_wf deleted); run=$(cli enqueue "$wf"); wait_status "$run" "succeeded|failed"
sql "UPDATE workflows SET active = false WHERE id = $wf; DELETE FROM nodes WHERE workflow_id = $wf AND id = 'r2';
     UPDATE workflows SET active = true WHERE id = $wf"
echo "    rejeu : $(cli replay "$run")"

echo; echo "=== 6. Jeton refusé par le fournisseur pendant le run (Subscription de r2 et r3)"
wf_process=$(new_wf general process); wf_ignore=$(new_wf general ignore)
sql "UPDATE subscriptions SET provider_revoked = true WHERE id = 1"
run_a=$(cli enqueue "$wf_process"); wait_status "$run_a" "held|succeeded|failed"
echo "  --- A (réglage « traiter ») : le fournisseur refuse le jeton"; show "$run_a"
run_b=$(cli enqueue "$wf_process"); wait_status "$run_b" "held|succeeded|failed"
echo "  --- B (« traiter ») : Subscription déjà à reconnecter"; show "$run_b"
run_c=$(cli enqueue "$wf_ignore"); wait_status "$run_c" "held|succeeded|failed"
echo "  --- C (« ignorer »)"; show "$run_c"
echo "    Subscription 1 : $(sql "SELECT state FROM subscriptions WHERE id = 1")"
echo "  --- reconnexion"; cli reconnect | sed 's/^/    /'
for r in "$run_a" "$run_b" "$run_c"; do wait_status "$r" "succeeded|failed|ignored"; show "$r"; done

# 6b et 6c : un run en attente ne bloque pas la modification du workflow ; sa reprise suit les règles du rejeu.
echo; echo "=== 6b. Run en attente, workflow désactivé pendant l'attente (réglage « traiter »)"
wf=$(new_wf general process); sql "UPDATE subscriptions SET provider_revoked = true WHERE id = 1"
run=$(cli enqueue "$wf"); wait_status "$run" "held|succeeded|failed"; show "$run"
sql "UPDATE workflows SET active = false WHERE id = $wf"
echo "  --- workflow désactivé, puis reconnexion"; cli reconnect | sed 's/^/    /'
wait_status "$run" "succeeded|failed|ignored"; show "$run"

echo; echo "=== 6c. Run en attente, nœud en échec supprimé pendant l'attente"
wf=$(new_wf general process); sql "UPDATE subscriptions SET provider_revoked = true WHERE id = 1"
run=$(cli enqueue "$wf"); wait_status "$run" "held|succeeded|failed"; show "$run"
sql "UPDATE workflows SET active = false WHERE id = $wf; DELETE FROM nodes WHERE workflow_id = $wf AND id = 'r2';
     UPDATE workflows SET active = true WHERE id = $wf"
echo "  --- r2 supprimé (workflow désactivé, modifié, réactivé), puis reconnexion"; cli reconnect | sed 's/^/    /'
wait_status "$run" "succeeded|failed|ignored"; show "$run"
echo "      message de r2 : $(sql "SELECT error_message FROM steps WHERE run_id = $run AND node_id = 'r2'")"
echo "    rejeu : $(cli replay "$run")"

echo; echo "=== 7. Délai dépassé : r2 poste le message mais répond trop tard"
script "timeout"; wf=$(new_wf); run=$(cli enqueue "$wf"); wait_status "$run" "succeeded|failed"; show "$run"
no_script

echo; echo "=== 8. Worker tué pendant le dernier essai"
# Délai d'appel long, pour avoir le temps de tuer le worker pendant l'appel.
CONNECTOR_TIMEOUT=30s dc up -d --wait worker >/dev/null 2>&1
script "503,503,503,hang"; wf=$(new_wf); run=$(cli enqueue "$wf")
job() { sql "SELECT j.attempt || ' ' || j.state FROM runs r JOIN river_job j ON j.id = r.job_id WHERE r.id = $run"; }
t=0; until [ "$(job)" = "4 running" ] || [ "$t" -ge "$TIMEOUT" ]; do sleep 0.5; t=$((t + 1)); done
echo "    tâche : $(job), worker tué"
dc kill worker >/dev/null; dc up -d worker >/dev/null 2>&1
t=0; until [[ "$(job)" =~ discarded ]] || [ "$t" -ge 120 ]; do sleep 1; t=$((t + 1)); done
echo "    après $t s : tâche $(job), run $(status "$run")"
echo "    sweep : $(cli sweep)"; show "$run"
no_script
echo "    rejeu : $(cli replay "$run")"; wait_status "$run" "succeeded|failed"; show "$run"
