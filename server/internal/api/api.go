// Package api is the API service: the only entry point for the web and
// mobile clients (ADR 0005).
package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"area/server/internal/config"
	"area/server/internal/httpserver"
)

// NewRouter returns the HTTP handler of the API service.
//
// The routes are registered on a standard *http.ServeMux (ADR 0015). The
// handlers generated from the public contract (#36) and the health endpoint
// (#67) will be registered on this mux.
func NewRouter(logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	return httpserver.Wrap(mux, logger)
}

// Run serves the API on cfg.Port until ctx is cancelled, then shuts down
// gracefully.
func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	listener, err := httpserver.Listen(ctx, cfg.Port)
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}
	if err := httpserver.Serve(ctx, listener, NewRouter(logger), logger); err != nil {
		return fmt.Errorf("api: %w", err)
	}
	return nil
}
