#!/bin/bash
# Says whether a CI workflow has work to do, for its job "changes" (#77):
# writes run=true or run=false to $GITHUB_OUTPUT. The workflows start on
# every pull request instead of filtering with paths, which would leave
# their required check waiting forever when they do not run.
#
# Environment, set by the workflow:
#   EVENT   github.event_name
#   PATHS   extended regex of the files the workflow checks, matched
#           against each path from the root of the repository. Each
#           workflow lists this script too: a change to it runs every CI
#           in full, instead of being checked by its own answer.
#
# Only a pull request skips work: it compares its merge commit with its
# first parent, main, and needs a checkout with fetch-depth: 2. Every other
# event runs everything: a push to main, a manual run, the weekly run of the
# server. On main, a green CI then always means a tested commit, which the
# mirror relies on: a skipped run would be green over a broken merge before
# it. A command that fails stops the script and fails the job, which fails
# the required check: the check never turns itself off.
set -euo pipefail

run() {
  echo "run=$1" >> "$GITHUB_OUTPUT"
  echo "run=$1"
  exit 0
}

if [ "$EVENT" != pull_request ]; then
  run true
fi

# --no-renames: a file moved out of a zone counts for the zone it leaves,
# not only for the one it reaches.
changed=$(git -c core.quotePath=false diff --name-only --no-renames HEAD^1 HEAD)

echo "Files changed:"
echo "$changed"
# grep answers 0 on a match, 1 on none, 2 on an error such as an invalid
# PATHS: an error fails the job instead of passing for "no match".
status=0
grep -qE "$PATHS" <<<"$changed" || status=$?
case "$status" in
  0) run true ;;
  1) run false ;;
  *) exit "$status" ;;
esac
