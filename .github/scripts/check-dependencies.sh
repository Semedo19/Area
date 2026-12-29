#!/bin/bash
# Fails when a dependency of a client, or a file embedded in the API, has a
# known vulnerability of high or critical severity (SEC-DEPS, ADR 0033).
# OSV-Scanner compares each version of a lockfile with the OSV database; it
# has no severity threshold of its own, so this script reads its report:
# - CVSS score of 7.0 or more: error, the check fails;
# - no score, as for a malicious package: error too, since nothing says it is
#   harmless;
# - below 7.0: warning, the check passes.
# Anything else fails: no network, no package read, unreadable report. The
# check never turns itself off.
#
# To accept a finding, add its id with a reason and an end date to
# osv-scanner.toml, next to the lockfile: OSV-Scanner then leaves it out of
# its report until that date.
#
# Usage, from the root of the repository:
#   .github/scripts/check-dependencies.sh LOCKFILE...
# Needs docker and jq, both on the ubuntu-24.04 runners.
set -euo pipefail

# Lowest CVSS score that blocks a pull request: high and critical.
THRESHOLD=7.0

# ghcr.io/google/osv-scanner:v2.8.1, pinned by digest, so that the scanner
# cannot change between two runs. To upgrade, read the digest of a version
# with
#   docker buildx imagetools inspect ghcr.io/google/osv-scanner:<version>
IMAGE=ghcr.io/google/osv-scanner@sha256:d643fe87a1690564aad3675d994a2b602b03ac8284f54ee832b2222d0c0c2612

if [ "$#" -eq 0 ]; then
  echo "usage: $0 LOCKFILE..." >&2
  exit 2
fi

# One object per vulnerability, the most severe first. Aliases (GHSA, CVE)
# are one group for OSV-Scanner. .fixed lists the versions that fix it.
# The texts come from a public database: line breaks and % are encoded, so
# that they cannot write a workflow command of their own in the CI log.
FINDINGS='
def oneline: gsub("[\r\n]+"; " ");
[ .results[].packages[] | . as $p | .groups[] | . as $g
  | [ $p.vulnerabilities[] | select(.id as $id | $g.ids | index($id)) ] as $v
  | ($g.max_severity // "" | tonumber? // null) as $score
  | {
      package: "\($p.package.name) \($p.package.version)" | oneline,
      id: $g.ids[0] | oneline,
      score: $score,
      blocking: ($score == null or $score >= $threshold),
      summary: ([ $v[].summary // empty ][0] // "no summary" | oneline),
      fixed: ([ $v[].affected[]? | select(.package.name == $p.package.name)
                | .ranges[]?.events[]?.fixed // empty ] | unique | join(", ") | oneline)
    } ]
| sort_by(-(.score // 11))[]'
ANNOTATION='
"::\(if .blocking then "error" else "warning" end) file=\($file)::"
+ ("\(.package): \(.summary) (\(.id), CVSS \(.score // "unknown"), "
   + (if .fixed == "" then "no fixed version" else "fixed in \(.fixed)" end)
   + ") https://osv.dev/\(.id)" | gsub("%"; "%25"))'
ROW='
def cell: gsub("(?<c>[\\\\|<>`\\[\\]])"; "\\\(.c)");
"| \(if .blocking then "blocks" else "warning" end) | \(.score // "unknown") | \(.package | cell) | \(.fixed | cell) | [\(.id | cell)](https://osv.dev/\(.id | @uri)) | \(.summary | cell) |"'

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
# The report on the page of the run; outside the CI, nowhere.
report=${GITHUB_STEP_SUMMARY:-/dev/null}
status=0
blocked=false

for lockfile in "$@"; do
  echo "== $lockfile"
  code=0
  docker run --rm -v "$PWD:/repo:ro" "$IMAGE" \
    scan source --format json --lockfile "/repo/$lockfile" \
    >"$work/report.json" 2>"$work/log" || code=$?
  cat "$work/log"
  printf '### Known vulnerabilities: `%s`\n\n' "$lockfile" >>"$report"

  # 0: nothing found. 1: vulnerabilities found. The others are failures:
  # 127 without the network, 128 when no package was read.
  if [ "$code" -ne 0 ] && [ "$code" -ne 1 ]; then
    echo "::error file=$lockfile::OSV-Scanner failed (exit $code): nothing was checked"
    printf 'The scan failed: nothing was checked.\n\n' >>"$report"
    status=1
    continue
  fi

  jq -c --argjson threshold "$THRESHOLD" "$FINDINGS" <"$work/report.json" >"$work/findings"

  if [ ! -s "$work/findings" ]; then
    if [ "$code" -eq 1 ]; then
      echo "::error file=$lockfile::OSV-Scanner found something that its report does not show"
      printf 'The report is unreadable.\n\n' >>"$report"
      status=1
      continue
    fi
    echo "No known vulnerability."
    printf 'None.\n\n' >>"$report"
    continue
  fi

  jq -r --arg file "$lockfile" "$ANNOTATION" <"$work/findings"
  {
    echo "| Verdict | CVSS | Package | Fixed in | Vulnerability | Summary |"
    echo "| --- | --- | --- | --- | --- | --- |"
    jq -r "$ROW" <"$work/findings"
    echo
  } >>"$report"
  if grep -q '"blocking":true' "$work/findings"; then
    status=1
    blocked=true
  fi
done

if [ "$blocked" = true ]; then
  echo "Blocked: upgrade the package, or accept the finding in osv-scanner.toml (ADR 0033)."
fi
exit "$status"
