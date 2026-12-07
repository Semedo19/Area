#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
GEN=openapitools/openapi-generator-cli:v7.28.0

npx -y @redocly/cli@2.44.0 lint openapi.yaml
(cd server && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0 -config api/config.yaml ../openapi.yaml)
gen() { docker run --rm -u "$(id -u):$(id -g)" -v "$PWD:/w" "$GEN" generate -i /w/openapi.yaml "$@" >/dev/null 2>&1; }
gen -g typescript-angular -o /w/web/gen
gen -g dart -o /w/mobile/dart --additional-properties=pubName=area_api
gen -g dart-dio -o /w/mobile/dio --additional-properties=pubName=area_api_dio
