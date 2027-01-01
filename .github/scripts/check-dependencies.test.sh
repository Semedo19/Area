#!/bin/bash
# Tests check-dependencies.sh without the network: a fake docker answers the
# report and the exit code of OSV-Scanner for each case. Needs jq.
# Run from anywhere: .github/scripts/check-dependencies.test.sh
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# A fake docker on the PATH: prints $work/<lockfile>.json and exits with
# $work/<lockfile>.code, for the last argument /repo/<lockfile>.
mkdir "$work/bin"
cat >"$work/bin/docker" <<EOF
#!/bin/bash
name=\${*: -1}
name=\${name#/repo/}
cat "$work/\$name.json"
exit "\$(cat "$work/\$name.code")"
EOF
chmod +x "$work/bin/docker"

# report NAME CODE [GROUP...]: the answer of OSV-Scanner for the lockfile
# NAME. A group is ID=SCORE, with an empty score for an unknown severity.
report() {
  local name=$1 code=$2 groups="" vulns="" group
  shift 2
  for group in "$@"; do
    groups="$groups${groups:+,}{\"ids\":[\"${group%%=*}\"],\"max_severity\":\"${group#*=}\"}"
    vulns="$vulns${vulns:+,}{\"id\":\"${group%%=*}\",\"summary\":\"$SUMMARY\",\"affected\":[{\"package\":{\"name\":\"lib\"},\"ranges\":[{\"events\":[{\"introduced\":\"0\"},{\"fixed\":\"1.2.4\"}]}]}]}"
  done
  echo "$code" >"$work/$name.code"
  if [ "$#" -eq 0 ]; then
    echo '{"results":[]}' >"$work/$name.json"
  else
    echo "{\"results\":[{\"packages\":[{\"package\":{\"name\":\"lib\",\"version\":\"1.2.3\"},\"groups\":[$groups],\"vulnerabilities\":[$vulns]}]}]}" >"$work/$name.json"
  fi
}
SUMMARY="Bad thing"

failures=0
fail() {
  echo "FAIL $1"
  sed 's/^/     /' "$work/out" "$work/summary"
  failures=$((failures + 1))
}

# expect NAME EXIT TEXT LOCKFILE...: the check on these lockfiles exits with
# EXIT, and TEXT is in its output or in the report of the run.
expect() {
  local name=$1 want=$2 text=$3 status=0
  shift 3
  : >"$work/summary"
  PATH="$work/bin:$PATH" GITHUB_STEP_SUMMARY="$work/summary" \
    bash "$here/check-dependencies.sh" "$@" >"$work/out" 2>&1 || status=$?
  if [ "$status" -ne "$want" ]; then
    fail "$name: exit $status, want $want"
  elif ! grep -qF -- "$text" "$work/out" "$work/summary"; then
    fail "$name: \"$text\" not found"
  else
    echo "ok   $name"
  fi
}

report clean 0
report critical 1 GHSA-a=9.8
report at 1 GHSA-a=7.0
report below 1 GHSA-a=6.9
report unknown 1 MAL-a=
report mixed 1 GHSA-low=3.1 GHSA-high=8.1
report ten 1 GHSA-a=10.0
report hidden 1
report offline 127
report nothing-read 128
SUMMARY='50% bad\n::error::forged | x'
report hostile 1 GHSA-a=5.0
printf 'not json' >"$work/garbage.json"
echo 0 >"$work/garbage.code"

expect "nothing found passes" 0 "No known vulnerability." clean
expect "critical blocks" 1 "::error file=critical::lib 1.2.3: Bad thing (GHSA-a, CVSS 9.8, fixed in 1.2.4)" critical
expect "10.0 blocks: compared as a number" 1 "| blocks | 10" ten
expect "7.0 blocks" 1 "::error file=at::" at
expect "6.9 warns" 0 "::warning file=below::" below
expect "unknown severity blocks" 1 "CVSS unknown" unknown
expect "one high among others blocks" 1 "::error file=mixed::lib 1.2.3: Bad thing (GHSA-high" mixed
expect "the lower one is still shown" 1 "::warning file=mixed::lib 1.2.3: Bad thing (GHSA-low" mixed
expect "a clean lockfile does not hide another" 1 "::error file=critical::" critical clean
expect "a finding missing from the report blocks" 1 "does not show" hidden
expect "no network blocks" 1 "exit 127" offline
expect "no package read blocks" 1 "exit 128" nothing-read
expect "a failed scan does not hide the next one" 1 "::error file=critical::" offline critical
expect "unreadable report blocks" 5 "" garbage
expect "no lockfile given is an error" 2 "usage:"
expect "a hostile summary stays on its line" 0 "50%25 bad ::error::forged | x (GHSA-a" hostile
expect "and in its cell" 0 "forged \\| x" hostile

if [ "$failures" -ne 0 ]; then
  echo "$failures failure(s)"
  exit 1
fi
