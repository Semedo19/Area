#!/bin/sh
# Tests deploy/check-secret-logs.sh without a stack: a fake docker prints the
# logs of each case. Run from anywhere: deploy/check-secret-logs.test.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# A fake docker on the PATH: `docker compose … logs` prints $work/logs.
mkdir "$work/bin"
cat >"$work/bin/docker" <<EOF
#!/bin/sh
cat "$work/logs"
EOF
chmod +x "$work/bin/docker"

cat >"$work/env" <<'EOF'
POSTGRES_PASSWORD=change-me-postgres-password
DB_API_PASSWORD="change-me-api-password"
CONNECTORS_TOKEN_API=change-me-connectors-token-api-000
GITHUB_CLIENT_ID=Iv1.0123456789abcdef
ANDROID_KEY_ALIAS=area-release-key
SCHEDULER_INTERVAL=30s
EOF

failures=0

# expect NAME EXIT LOG_LINE [EXTRA_FILE]: the check on a log made of
# LOG_LINE must exit with EXIT.
expect() {
  printf '%s\n' 'api listening on :8080' "$3" >"$work/logs"
  status=0
  PATH="$work/bin:$PATH" ENV_FILE="$work/env" \
    "$here/check-secret-logs.sh" ${4:+"$4"} >"$work/out" 2>&1 || status=$?
  if [ "$status" -eq "$2" ]; then
    echo "ok   $1"
  else
    echo "FAIL $1: exit $status, want $2"
    sed 's/^/     /' "$work/out"
    failures=$((failures + 1))
  fi
}

printf 'USER_PASSWORD=correct horse battery\n' >"$work/extra"

expect "clean logs" 0 'workflow run succeeded'
expect "a password of .env" 1 'dsn=postgres://api:change-me-api-password@db'
expect "a token of .env" 1 'auth with change-me-connectors-token-api-000'
expect "a client id is not secret" 0 'client Iv1.0123456789abcdef'
expect "a key alias is not secret" 0 'signed with area-release-key'
expect "a value of the extra file" 1 'login correct horse battery' "$work/extra"
expect "a GitHub token" 1 'token gho_0123456789abcdefghijklmnopqrstuvwxyzAB'
expect "a bearer header" 1 'Authorization: Bearer abcdefghijklmnop0123'
expect "a token field" 1 '{"access_token": "abcdefgh12345"}'
# The $ are part of the hash, not variables.
# shellcheck disable=SC2016
expect "a password hash" 1 'hash $argon2id$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA'

# The output names what it found, never its value.
printf '%s\n' 'dsn=postgres://api:change-me-api-password@db' >"$work/logs"
PATH="$work/bin:$PATH" ENV_FILE="$work/env" \
  "$here/check-secret-logs.sh" >"$work/out" 2>&1 || true
if grep -q 'DB_API_PASSWORD' "$work/out" && ! grep -q 'change-me-api-password' "$work/out"; then
  echo "ok   the output names the variable, not its value"
else
  echo "FAIL the output must name DB_API_PASSWORD without its value"
  failures=$((failures + 1))
fi

printf 'SHORT_TOKEN=abc\n' >"$work/env"
expect "a value too short to search fails" 1 'workflow run succeeded'

[ "$failures" -eq 0 ]
