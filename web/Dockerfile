# syntax=docker/dockerfile:1.10
#
# Image of the web client: the Angular build served by nginx, which also passes
# /api to the API service on the same origin (ADR 0008, session cookie).
# compose.yaml gives the contracts as an additional build context:
#   docker build --build-context contracts=../contracts .

# --- API client, generated from the contract (ADR 0006, ADR 0011) ----------
# Same image and digest as web/tool/generate-api.mjs and mobile/Dockerfile.
FROM openapitools/openapi-generator-cli:v7.28.0@sha256:249e571fca62e542534772bbc20a9f9f76bccedd3632c865a9c12a0450cbfb30 AS api-client
COPY --from=contracts openapi.yaml /contracts/openapi.yaml
# The Angular version of web/package.json, as web/tool/generate-api.mjs does.
COPY package.json /web/package.json
# No network for the third-party generator; its warnings and errors stay in
# the build log, and pipefail keeps its exit code.
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
RUN NG_VERSION="$(sed -n 's/.*"@angular\/core": "[^0-9]*\([0-9.]*\)".*/\1/p' /web/package.json)" \
 && test -n "${NG_VERSION}" \
 && java -jar /opt/openapi-generator/modules/openapi-generator-cli/target/openapi-generator-cli.jar generate \
      --input-spec /contracts/openapi.yaml \
      --generator-name typescript-angular \
      --output /api \
      --additional-properties "ngVersion=${NG_VERSION}" \
      | { grep -E 'WARN|ERROR' || true; }

# --- Build ------------------------------------------------------------------
# Node 22, the version of web/.nvmrc.
FROM node:22.24.0-alpine@sha256:2dcba0c1231f6aeb65339ab6c76a46f4c1e5f697de5a48243abdcbf50edbc498 AS build
WORKDIR /web

# Dependencies first, so that a code change does not download them again.
# npm ci checks each package hash against package-lock.json (SEC-DEPS).
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund

COPY . .
COPY --from=api-client /api src/generated/api
# ng build directly: npm run build would first run the prebuild script, which
# calls Docker and cannot run inside a build.
RUN npx ng build

# --- Run time: nginx as a non-root user, listening on 8080 ------------------
FROM nginxinc/nginx-unprivileged:1.30.6-alpine@sha256:f5116ed4606f3eb015dd4a8e28cb9b351476dc0ad4bc6e9f93b19cec130cdf03 AS runtime
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY security-headers.conf /etc/nginx/snippets/security-headers.conf
COPY --from=build /web/dist/web/browser /usr/share/nginx/html
EXPOSE 8080
