#!/usr/bin/env bash
# Lance les tests du PoC de la valeur manquante (ADR 0009) avec Go 1.27, dans un conteneur jetable.
# Code de sortie non nul si une règle ne se comporte pas comme annoncé.
set -euo pipefail
cd "$(dirname "$0")"

docker run --rm -v "$PWD":/src:ro -w /src golang:1.27-alpine sh -c 'go vet ./... && go test -count=1 -v ./...'
