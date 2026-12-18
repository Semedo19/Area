#!/bin/sh
# SYS-SECRETS: checks that no secret appears in the logs of the services of
# the compose. Run it after a full run, before stopping the stack: it reads
# the logs of the containers that still exist, and a `docker compose down` or
# a recreated container deletes what it must check.
#   deploy/check-secret-logs.sh [EXTRA_FILE]
#
# It looks for, in the logs of every service:
# - the value of each secret of .env: every variable whose name holds
#   PASSWORD, SECRET, TOKEN or KEY, but the names, ids and versions
#   (ANDROID_KEY_ALIAS, DISCORD_CLIENT_ID…). The rule is written at the top
#   of .env.example: a secret named otherwise is not searched;
# - the values of EXTRA_FILE, one NAME=value per line, for the secrets that
#   only exist at run time, such as a user's password or session token;
# - the shapes of the tokens no file holds (see SHAPES below).
#
# It prints the names of what it found, never a value. ENV_FILE replaces
# .env; COMPOSE_PROJECT_NAME picks the stack, as for docker compose.
# Exit codes: 0 nothing found; 1 a secret found, or a value too short to
# search; 2 nothing could be checked (unreadable file, docker compose that
# fails, no container or no log line).
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
env_file=${ENV_FILE:-$root/.env}
extra_file=${1:-}

# A value shorter than this would match by chance: it is reported, not
# searched.
min_length=8

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
# The logs and the values stay readable by this user only, and are deleted
# on exit.
chmod 700 "$work"

cannot_check() {
  echo "$1" >&2
  exit 2
}

[ -r "$env_file" ] || cannot_check "Cannot read $env_file"
if [ -n "$extra_file" ] && [ ! -r "$extra_file" ]; then
  cannot_check "Cannot read $extra_file"
fi

compose() {
  docker compose --project-directory "$root" --env-file "$env_file" "$@"
}

# The errors of docker compose are kept apart: shown when it fails, and never
# searched as logs.
compose ps -a -q >"$work/containers" 2>"$work/errors" ||
  cannot_check "docker compose ps failed: $(cat "$work/errors")"
# No container: no stack started, another COMPOSE_PROJECT_NAME, or a stack
# already stopped by down. Empty logs would prove nothing.
[ -s "$work/containers" ] ||
  cannot_check "No container for this stack: start it, and check before docker compose down."
compose logs --no-color --no-log-prefix >"$work/logs" 2>"$work/errors" ||
  cannot_check "docker compose logs failed: $(cat "$work/errors")"
[ -s "$work/logs" ] || cannot_check "The services wrote no log line."

found=0
skipped=0
searched=0

# Searches the value in $work/value, named $1. The value goes through a file,
# never through the command line, which other users can read.
search() {
  if grep -qF -f "$work/value" "$work/logs"; then
    echo "FOUND in the logs: $1"
    found=1
  fi
}

# Reads NAME=value lines, without running them: the file is data, not a
# script. As docker compose does, quotes around the value are removed, and
# so is a comment after an unquoted value (a # after a space).
values() {
  awk '
    /^[A-Za-z_][A-Za-z0-9_]*=/ {
      name = $0; sub(/=.*/, "", name)
      value = $0; sub(/^[^=]*=/, "", value)
      if (value ~ /^".*"$/ || value ~ /^\047.*\047$/) {
        value = substr(value, 2, length(value) - 2)
      } else {
        sub(/[ \t]+#.*$/, "", value)
      }
      print name " " value
    }
  ' "$1"
}

check() {
  while read -r name value; do
    [ -n "$value" ] || continue
    if [ "${#value}" -lt "$min_length" ]; then
      echo "Too short to search, set a longer value: $name"
      skipped=1
      continue
    fi
    searched=$((searched + 1))
    printf '%s\n' "$value" >"$work/value"
    search "$name"
  done
}

# The secrets of .env, by name. The rest (addresses, intervals, ids) is not
# secret.
values "$env_file" |
  grep -E '^[A-Z0-9_]*(PASSWORD|SECRET|TOKEN|KEY)[A-Z0-9_]* ' |
  grep -vE '^[A-Z0-9_]*_(ALIAS|VERSION|FILE|ID) ' >"$work/secrets" || true
check <"$work/secrets"

if [ -n "$extra_file" ]; then
  values "$extra_file" >"$work/extra"
  check <"$work/extra"
fi

# SHAPES: tokens that no file holds, as extended regular expressions, one per
# line after the name reported. A JSON token field set to "[REDACTED]" is
# what the server writes on purpose (internal/logging), not a leak.
cat >"$work/shapes" <<'EOF'
github-token gh[opsur]_[A-Za-z0-9]{30,}
discord-bot-token [MN][A-Za-z0-9_-]{23,}\.[A-Za-z0-9_-]{6}\.[A-Za-z0-9_-]{27,}
google-access-token ya29\.[A-Za-z0-9_-]{20,}
google-refresh-token 1//[A-Za-z0-9_-]{20,}
jwt eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}
bearer-header [Bb]earer [A-Za-z0-9._~+/-]{16,}
token-field "(access_token|refresh_token|id_token|token)" *: *"[^"[][^"]{7,}"
connection-string-password [a-z][a-z0-9+.-]*://[^:/@ ]+:[^@/ ]+@
password-hash \$argon2(id|i|d)\$
EOF
while read -r name pattern; do
  if grep -qE -- "$pattern" "$work/logs"; then
    echo "FOUND in the logs: $name"
    found=1
  fi
done <"$work/shapes"

shapes=$(wc -l <"$work/shapes")
lines=$(wc -l <"$work/logs")
summary="$searched values and $shapes token shapes searched in $lines lines of logs"
if [ "$found" -ne 0 ]; then
  echo "Secrets found: $summary."
  exit 1
fi
if [ "$skipped" -ne 0 ]; then
  echo "No secret found ($summary), but some values were too short to search."
  exit 1
fi
echo "No secret found: $summary."
