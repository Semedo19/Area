#!/bin/sh
# Checks that .env.example lists every variable compose.yaml reads from .env,
# each in a block that starts with its description, and that every required
# one (not commented out) has a placeholder value.
# Run from anywhere: deploy/check-env-example.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
compose="$root/compose.yaml"
example="$root/.env.example"

# ${VAR}, ${VAR:-…}, ${VAR:?…}, but not $${VAR}, which the container's shell
# reads; then the secrets read from the environment.
used=$(
  {
    grep -oE '(^|[^$])\$\{[A-Z_][A-Z0-9_]*' "$compose" | sed 's/.*{//'
    grep -oE 'environment: [A-Z_][A-Z0-9_]*$' "$compose" | sed 's/environment: //'
  } | sort -u
)

# One line per variable of .env.example: NAME STATE, where STATE is ok,
# undescribed or empty (required, no value). A required variable needs its own
# comment right above it; optional ones, commented out, may share the comment
# of their group.
listed=$(awk '
  /^[[:space:]]*$/ { described = 0; next }
  /^#?[A-Z_][A-Z0-9_]*=/ {
    line = $0; optional = sub(/^#/, "", line)
    name = line; sub(/=.*/, "", name)
    value = line; sub(/^[^=]*=/, "", value)
    if (!described) state = "undescribed"
    else if (!optional && value == "") state = "empty"
    else state = "ok"
    print name, state
    if (!optional) described = 0
    next
  }
  /^#/ { described = 1 }
' "$example")

status=0
for name in $used; do
  state=$(printf '%s\n' "$listed" | awk -v n="$name" '$1 == n { print $2; exit }')
  case $state in
    ok) ;;
    "") echo "missing from .env.example: $name"; status=1 ;;
    undescribed) echo "no description above it in .env.example: $name"; status=1 ;;
    empty) echo "required but without a placeholder value in .env.example: $name"; status=1 ;;
  esac
done
if [ "$status" -eq 0 ]; then
  echo ".env.example lists the $(printf '%s\n' "$used" | wc -l | tr -d ' ') variables of compose.yaml"
fi
exit "$status"
