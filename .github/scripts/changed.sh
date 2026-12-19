#!/bin/bash
# Says whether a CI workflow has work to do, for its job "changes" (#77):
# writes run=true or run=false to $GITHUB_OUTPUT. The workflows start on
# every pull request instead of filtering with paths, which would leave
# their required check waiting forever when they do not run.
#
# Environment, set by the workflow:
#   EVENT   github.event_name
#   BEFORE  github.event.before: the commit main was on before a push
#   PATHS   extended regex of the files the workflow checks, matched
#           against each path from the root of the repository. Each
#           workflow lists this script too: a change to it runs every CI
#           in full, instead of being checked by its own answer.
#
# Needs a checkout with fetch-depth: 2. A pull request compares its merge
# commit with its first parent, main. A push to main compares with BEFORE,
# which also covers a rebase merge of several commits. Any other event (a
# manual run, the weekly run of the server) runs everything, and so does a
# push whose BEFORE cannot be fetched. A command that fails stops the script
# and fails the job, which fails the required check: the check never turns
# itself off.
set -euo pipefail

run() {
  echo "run=$1" >> "$GITHUB_OUTPUT"
  echo "run=$1"
  exit 0
}

case "$EVENT" in
  pull_request)
    changed=$(git -c core.quotePath=false diff --name-only HEAD^1 HEAD)
    ;;
  push)
    if ! git fetch --no-tags --depth=1 origin "$BEFORE"; then
      echo "::notice::$BEFORE cannot be fetched: everything runs"
      run true
    fi
    changed=$(git -c core.quotePath=false diff --name-only "$BEFORE" HEAD)
    ;;
  *)
    run true
    ;;
esac

echo "Files changed:"
echo "$changed"
if grep -qE "$PATHS" <<<"$changed"; then
  run true
fi
run false
