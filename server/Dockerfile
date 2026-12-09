# syntax=docker/dockerfile:1.10
#
# Images of the server: one build stage, then one target per service, which
# holds only its own executable (ADR 0005). compose.yaml picks the target of
# each service, and gives the contracts as an additional build context:
#   docker build --build-context contracts=../contracts --target api .

# --- Build: generate from the contract, then compile every command ---------
# Same Go version as go.mod.
FROM golang:1.27.4-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28 AS build

# The generators look for the contract in ../../../contracts, from
# internal/api and internal/apidocs: keep the layout of the repository.
WORKDIR /src/server

# Dependencies first, so that a code change does not download them again.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY --from=contracts . /src/contracts
COPY . .

# go generate writes the API code from the contract and downloads Swagger UI,
# checked against its integrity hash (ADR 0011, ADR 0018): neither is
# committed. CGO is off, so the binaries need no C library at run time.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go generate ./... \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

# --- Run time: no shell, no package manager, a non-root user ----------------
# distroless/static holds the CA certificates (HTTPS calls to the services)
# and the time zones, and runs as uid 65532.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS runtime

FROM runtime AS migrate
COPY --from=build /out/migrate /usr/local/bin/migrate
ENTRYPOINT ["/usr/local/bin/migrate"]

FROM runtime AS scheduler
COPY --from=build /out/scheduler /usr/local/bin/scheduler
ENTRYPOINT ["/usr/local/bin/scheduler"]

FROM runtime AS worker
COPY --from=build /out/worker /usr/local/bin/worker
ENTRYPOINT ["/usr/local/bin/worker"]

FROM runtime AS connectors
COPY --from=build /out/connectors /usr/local/bin/connectors
ENTRYPOINT ["/usr/local/bin/connectors"]

# Last, so that a build without --target gives the API.
FROM runtime AS api
COPY --from=build /out/api /usr/local/bin/api
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]
