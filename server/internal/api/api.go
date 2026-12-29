// Package api is the API service: the only entry point for the web and
// mobile clients (ADR 0005).
package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"area/server/internal/apidocs"
	"area/server/internal/generated/publicapi"
	"area/server/internal/httpserver"
)

// BaseURL is the prefix of every route of the API, the servers entry of
// contracts/openapi.yaml: the web server forwards /api/* to this service.
const BaseURL = "/api"

// MaxBodyBytes bounds the body of a request. The generated code reads a body
// in full before decoding it; a larger one fails to decode and answers 400
// invalid_request, like any unreadable body. The largest body of the contract,
// a workflow, stays far below.
const MaxBodyBytes = 1 << 20

// NewRouter returns the HTTP handler of the API service, serving the
// operations of server.
//
// The routes are registered on a standard *http.ServeMux (ADR 0015): every
// operation of the public contract, through the code generated from it, and
// the description of the API with its browsable interface (ADR 0018). Every
// operation that the contract does not declare public needs a session
// (ADR 0008), and the public operations of the accounts are limited (ADR 0032),
// as is the link of an identity (ADR 0034).
func NewRouter(logger *slog.Logger, server *Server) http.Handler {
	mux := http.NewServeMux()
	// The last one runs first: a web login from another origin is refused
	// before it counts as an attempt.
	middlewares := []publicapi.StrictMiddlewareFunc{server.limitAttempts, server.authenticate}
	operations := publicapi.NewStrictHandlerWithOptions(server, middlewares, publicapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  invalidRequest,
		ResponseErrorHandlerFunc: internalError(logger),
	})
	publicapi.HandlerWithOptions(operations, publicapi.StdHTTPServerOptions{
		BaseURL:          BaseURL,
		BaseRouter:       mux,
		Middlewares:      []publicapi.MiddlewareFunc{boundBody},
		ErrorHandlerFunc: invalidRequest,
	})
	apidocs.Register(mux)
	// Any other path under /api: the error format of the contract, not the
	// plain text of the ServeMux. A wrong method on a known path also lands
	// here, as a 404 rather than a 405: the contract declares neither.
	mux.HandleFunc(BaseURL+"/", func(w http.ResponseWriter, _ *http.Request) {
		writeAPIError(w, http.StatusNotFound, publicapi.ApiErrorCodeNotFound, "no such route")
	})
	return httpserver.Wrap(mux, logger)
}

// boundBody limits the body of a request to MaxBodyBytes. It runs once the
// ServeMux has routed the request, so the request log keeps the route.
func boundBody(next http.Handler) http.Handler {
	return http.MaxBytesHandler(next, MaxBodyBytes)
}

// Run serves the operations of server on port until ctx is cancelled, then
// shuts down gracefully.
func Run(ctx context.Context, port int, server *Server, logger *slog.Logger) error {
	listener, err := httpserver.Listen(ctx, port)
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}
	if err := httpserver.Serve(ctx, listener, NewRouter(logger, server), logger); err != nil {
		return fmt.Errorf("api: %w", err)
	}
	return nil
}
