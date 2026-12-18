#!/bin/sh
# Tests deploy/check-secret-logs.sh without a stack: a fake docker answers
# each case. Run from anywhere: deploy/check-secret-logs.test.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# A fake docker on the PATH. `docker compose … ps -a -q` prints the ids of
# $work/containers; `docker compose … logs` prints $work/logs. When
# $work/broken exists, both fail with its text on stderr.
mkdir "$work/bin"
cat >"$work/bin/docker" <<EOF
#!/bin/sh
if [ -e "$work/broken" ]; then
  cat "$work/broken" >&2
  exit 1
fi
case " \$* " in
  *" ps "*) cat "$work/containers" ;;
  *" logs "*) cat "$work/logs" ;;
esac
EOF
chmod +x "$work/bin/docker"

cat >"$work/env.default" <<'EOF'
POSTGRES_PASSWORD=change-me-postgres-password
DB_API_PASSWORD="change-me-api-password"
DB_WORKER_PASSWORD='change-me-worker-password'
DB_SCHEDULER_PASSWORD=change-me-scheduler-password # rotated each term
CONNECTORS_TOKEN_API=change-me-connectors-token-api-000
GITHUB_CLIENT_ID=Iv1.0123456789abcdef
ANDROID_KEY_ALIAS=area-release-key
SCHEDULER_INTERVAL=30s
EOF
printf 'USER_PASSWORD=correct horse battery\n' >"$work/extra"

failures=0

# run [EXTRA_FILE]: the check on the current fake stack, its output in
# $work/out, its exit code in $status.
run() {
  status=0
  PATH="$work/bin:$PATH" ENV_FILE="$work/env" \
    "$here/check-secret-logs.sh" ${1:+"$1"} >"$work/out" 2>&1 || status=$?
}

verdict() {
  if [ "$status" -eq "$2" ]; then
    echo "ok   $1"
  else
    echo "FAIL $1: exit $status, want $2"
    sed 's/^/     /' "$work/out"
    failures=$((failures + 1))
  fi
}

# expect NAME EXIT LOG_LINE [EXTRA_FILE]: the check on a running stack
# whose log is LOG_LINE must exit with EXIT.
expect() {
  cp "$work/env.default" "$work/env"
  printf 'c0ffee\n' >"$work/containers"
  printf '%s\n' 'api listening on :8080' "$3" >"$work/logs"
  rm -f "$work/broken"
  run ${4:+"$4"}
  verdict "$1" "$2"
}

# The fake tokens below are cut in two quoted parts, joined by the shell:
# whole in this file, the secrets scan (.github/workflows/secrets.yml) would
# find them, and try them against their provider.
expect "clean logs" 0 'workflow run succeeded'
expect "a password of .env" 1 'dsn=api password change-me-api-password'
expect "a single-quoted value" 1 'auth with change-me-worker-password'
expect "a value before a comment" 1 'auth with change-me-scheduler-password'
expect "a token of .env" 1 'auth with change-me-connectors-token-api-000'
expect "a client id is not secret" 0 'client Iv1.0123456789abcdef'
expect "a key alias is not secret" 0 'signed with area-release-key'
expect "a value of the extra file" 1 'login correct horse battery' "$work/extra"
expect "a GitHub token" 1 'token gho_''0123456789abcdefghijklmnopqrstuvwxyzAB'
expect "a Google access token" 1 'with ya29.''a0AfB_byC0123456789abcdef'
expect "a Google refresh token" 1 'refresh 1//''0gABCDEFGHIJKLMNOPQRSTUVWXYZ'
expect "a JWT" 1 'id eyJhbGciOiJSUzI1NiJ9.''eyJzdWIiOiIxMjM0In0.c2ln'
expect "a bearer header" 1 'Authorization: Bearer abcdefghijklmnop0123'
expect "a token field" 1 '{"access_token": "abcdefgh12345"}'
expect "a redacted token field is not a leak" 0 '{"token":"[REDACTED]"}'
expect "a connection string with a password" 1 'open postgres''://api:hunter2@db:5432/area'
expect "an address without a password" 0 'listening on http://localhost:8080/api'
# The $ are part of the hash, not variables.
# shellcheck disable=SC2016
expect "a password hash" 1 'hash $argon2id$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA'

# The output names what it found, never its value.
expect "the output names the variable" 1 'dsn=api password change-me-api-password'
if grep -q 'DB_API_PASSWORD' "$work/out" && ! grep -q 'change-me-api-password' "$work/out"; then
  echo "ok   the output does not hold the value"
else
  echo "FAIL the output must name DB_API_PASSWORD without its value"
  failures=$((failures + 1))
fi

# Nothing to check is not a proof.
: >"$work/containers"
run
verdict "no container fails" 2

printf 'c0ffee\n' >"$work/containers"
: >"$work/logs"
run
verdict "no log line fails" 2

printf 'Cannot connect to the Docker daemon\n' >"$work/broken"
run
verdict "a docker failure fails" 2
if grep -q 'Cannot connect to the Docker daemon' "$work/out"; then
  echo "ok   a docker failure shows its error"
else
  echo "FAIL a docker failure must show its error"
  failures=$((failures + 1))
fi
rm -f "$work/broken"

printf 'SHORT_TOKEN=abc\n' >"$work/env"
printf 'workflow run succeeded\n' >"$work/logs"
run
verdict "a value too short to search fails" 1

[ "$failures" -eq 0 ]
