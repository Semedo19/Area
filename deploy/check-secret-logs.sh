#!/bin/sh
# SYS-SECRETS: checks that no secret appears in the logs of the services of
# the compose. Run it after a full run, from anywhere:
#   deploy/check-secret-logs.sh [EXTRA_FILE]
#
# It looks for, in the logs of every service:
# - the value of each secret of .env: every variable whose name holds
#   PASSWORD, SECRET, TOKEN or KEY, but the names, ids and versions
#   (ANDROID_KEY_ALIAS, DISCORD_CLIENT_ID…);
# - the values of EXTRA_FILE, one NAME=value per line, for the secrets that
#   only exist at run time, such as a user's password or session token;
# - the shapes of the tokens no file holds: the delegated tokens of GitHub,
#   a Discord bot token, a bearer header, a JSON token field, a password hash.
#
# It prints the names of what it found, never a value, and exits with 1 if
# it found anything. ENV_FILE replaces .env; COMPOSE_PROJECT_NAME picks the
# stack, as for docker compose.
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

if [ ! -r "$env_file" ]; then
  echo "Cannot read $env_file" >&2
  exit 2
fi
if [ -n "$extra_file" ] && [ ! -r "$extra_file" ]; then
  echo "Cannot read $extra_file" >&2
  exit 2
fi

docker compose --project-directory "$root" --env-file "$env_file" \
  logs --no-color --no-log-prefix >"$work/logs" 2>&1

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
# script. Quotes around the value are removed, as docker compose does.
values() {
  sed -n 's/^\([A-Za-z_][A-Za-z0-9_]*\)=\(.*\)$/\1 \2/p' "$1" |
    sed -e "s/ '\(.*\)'$/ \1/" -e 's/ "\(.*\)"$/ \1/'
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

# Shapes of tokens that no file holds. Extended regular expressions, one per
# line, after the name reported.
while read -r name pattern; do
  if grep -qE -- "$pattern" "$work/logs"; then
    echo "FOUND in the logs: $name"
    found=1
  fi
done <<'EOF'
github-token gh[opsur]_[A-Za-z0-9]{30,}
discord-bot-token [MN][A-Za-z0-9_-]{23,}\.[A-Za-z0-9_-]{6}\.[A-Za-z0-9_-]{27,}
bearer-header [Bb]earer [A-Za-z0-9._~+/-]{16,}
token-field "(access_token|refresh_token|token)" *: *"[^"]{8,}"
password-hash \$argon2(id|i|d)\$
EOF

lines=$(wc -l <"$work/logs")
searched="$searched values and 5 token shapes searched in $lines lines of logs"
if [ "$found" -ne 0 ]; then
  echo "Secrets found: $searched."
  exit 1
fi
if [ "$skipped" -ne 0 ]; then
  echo "No secret found ($searched), but some values were too short to search."
  exit 1
fi
echo "No secret found: $searched."
