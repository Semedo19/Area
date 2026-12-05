FROM golang:1-alpine AS build
WORKDIR /src
# Dépendances figées par go.mod et go.sum : après avoir ajouté une bibliothèque, lancer go mod tidy en local.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/...

FROM alpine:3
COPY --from=build /out/ /usr/local/bin/
