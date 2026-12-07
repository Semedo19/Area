#!/usr/bin/env bash
# Lance les tests du PoC about.json (ADR 0012) avec Go 1.27, dans un conteneur jetable.
# Code de sortie non nul si le document ou la politique de version ne se comporte pas comme annoncé.
set -euo pipefail
cd "$(dirname "$0")"

# Sous Git Bash (Windows), sans cette variable, /src serait converti en chemin Windows avant d'arriver à Docker.
export MSYS_NO_PATHCONV=1

docker run --rm -v "$PWD":/src:ro -w /src golang:1.27-alpine sh -c 'go vet ./... && go test -count=1 -v ./...'
