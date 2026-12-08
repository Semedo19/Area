#!/usr/bin/env bash
# Generates the Dart client of the public API, from contracts/openapi.yaml, into
# mobile/generated/area_api/ (ADR 0011). The generated package is never committed
# nor edited by hand: run this script again after every contract change.
#
# Needs Docker only. The image of openapi-generator (7.28.0, ADR 0006, pinned by
# digest) is read from the api-client stage of mobile/Dockerfile: it is written
# in one place only, and the APK is built with the same generator.
set -euo pipefail

mobile="$(cd "$(dirname "$0")/.." && pwd)"
repo="$(dirname "$mobile")"
image="$(sed -n 's/^FROM \(openapitools\/openapi-generator-cli[^ ]*\) AS api-client$/\1/p' "$mobile/Dockerfile")"
if [ -z "$image" ]; then
  echo "No 'FROM openapitools/openapi-generator-cli… AS api-client' in mobile/Dockerfile" >&2
  exit 1
fi

# Git Bash on Windows would rewrite the /contracts and /out paths given to
# docker; Linux, macOS and WSL ignore this variable.
export MSYS_NO_PATHCONV=1

rm -rf "$mobile/generated/area_api"
mkdir -p "$mobile/generated"
# The third-party generator reads the contract only, writes generated/ only,
# and has no network. Its warnings and errors stay visible; the rest of its
# log is dropped.
docker run --rm --network none --user "$(id -u):$(id -g)" \
  --volume "$repo/contracts:/contracts:ro" \
  --volume "$mobile/generated:/out" \
  "$image" generate \
  --input-spec /contracts/openapi.yaml \
  --generator-name dart \
  --output /out/area_api \
  --additional-properties pubName=area_api \
  --global-property apiTests=false,modelTests=false,apiDocs=false,modelDocs=false \
  | { grep -E 'WARN|ERROR' || true; }
echo "Generated mobile/generated/area_api from contracts/openapi.yaml"
