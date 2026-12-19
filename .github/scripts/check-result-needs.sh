#!/bin/bash
# Checks that the ruleset protect-main requires every job of every CI
# workflow (#77). The ruleset requires one job per workflow, result, which
# waits for the jobs listed in its needs: a job left out of them could fail
# while its pull request stays mergeable.
#
# For each workflow started by pull_request, fails when:
# - it has no job result;
# - result is not run with if: always(): a job that fails would skip it,
#   and a skipped job counts as passed;
# - a job of the workflow is missing from the needs of result.
# A new workflow still needs its own result added to the ruleset by hand:
# the ruleset is not readable from here.
#
# Needs yq (mikefarah, v4): 4.54.3 on the ubuntu-24.04 runners at the end
# of 11/2026, tested locally with 4.45.4. Without it, the step fails.
# Run from anywhere: .github/scripts/check-result-needs.sh
set -euo pipefail
export LC_ALL=C

cd "$(dirname "$0")/../.."

status=0
checked=0
fail() {
  echo "::error file=$1::$2"
  status=1
}

for workflow in .github/workflows/*.yml .github/workflows/*.yaml; do
  [ -e "$workflow" ] || continue

  # on: pull_request, on: [push, pull_request] or on: {pull_request: …}.
  # One yq query per form: combined with or, yq answered false for a map
  # that has pull_request.
  case "$(yq '.on | tag' "$workflow")" in
    '!!str') started=$(yq '.on == "pull_request"' "$workflow") ;;
    '!!seq') started=$(yq '.on | any_c(. == "pull_request")' "$workflow") ;;
    '!!map') started=$(yq '.on | has("pull_request")' "$workflow") ;;
    *) fail "$workflow" "on: is neither an event, a list nor a map"; continue ;;
  esac
  if [ "$started" != true ]; then
    echo "skipped  $workflow: not started by pull_request"
    continue
  fi
  checked=$((checked + 1))

  if [ "$(yq '.jobs | has("result")' "$workflow")" != true ]; then
    fail "$workflow" "no job result: protect-main requires nothing of this workflow"
    continue
  fi

  if [ "$(yq '.jobs.result.if' "$workflow")" != "always()" ]; then
    fail "$workflow" "result must run with if: always(), or a failed job skips it and it counts as passed"
  fi

  jobs=$(yq '.jobs | keys | .[] | select(. != "result")' "$workflow" | sort)
  # needs: one job or a list of jobs.
  needs=$(yq '[.jobs.result.needs] | flatten | .[]' "$workflow" | sort)
  missing=$(comm -23 <(echo "$jobs") <(echo "$needs"))
  if [ -n "$missing" ]; then
    fail "$workflow" "jobs missing from the needs of result, so not required: $(echo $missing)"
    continue
  fi

  echo "ok       $workflow"
done

# A check that finds nothing to check must not pass.
if [ "$checked" -eq 0 ]; then
  echo "::error::no workflow started by pull_request found: nothing was checked"
  status=1
fi

exit "$status"
