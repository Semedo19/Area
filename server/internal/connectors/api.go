package connectors

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"area/server/internal/generated/connectorsapi"
	"area/server/internal/httpserver"
)

// BaseURL is the prefix of every route of the internal API, the servers entry
// of server/contracts/connectors.yaml.
const BaseURL = "/internal"

// Server implements every operation of the internal contract
// (connectorsapi.StrictServerInterface). The business operations come with
// their tickets: linking a service (#39), polling an Action (#49), running a
// REAction (#48).
type Server struct{}

var _ connectorsapi.StrictServerInterface = Server{}

// GetHealth answers as soon as the service serves requests (SYS-HEALTH).
func (Server) GetHealth(context.Context, connectorsapi.GetHealthRequestObject) (connectorsapi.GetHealthResponseObject, error) {
	return connectorsapi.GetHealth200JSONResponse{Status: connectorsapi.Ok}, nil
}

// NewRouter returns the HTTP handler of the internal API: every operation of
// the internal contract, behind the caller check of ADR 0022, on a standard
// *http.ServeMux (ADR 0015).
func NewRouter(callers Callers, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	middlewares := []connectorsapi.StrictMiddlewareFunc{authorize(callers, logger)}
	operations := connectorsapi.NewStrictHandlerWithOptions(Server{}, middlewares, connectorsapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  invalidRequest,
		ResponseErrorHandlerFunc: internalError(logger),
	})
	connectorsapi.HandlerWithOptions(operations, connectorsapi.StdHTTPServerOptions{
		BaseURL:    BaseURL,
		BaseRouter: mux,
	})
	return httpserver.Wrap(mux, logger)
}

// invalidRequest handles a request that the generated code cannot read. No
// operation takes a parameter or a body yet: the first one that does adds
// invalid_request to the contract.
func invalidRequest(w http.ResponseWriter, _ *http.Request, _ error) {
	http.Error(w, "invalid request", http.StatusBadRequest)
}

// internalError logs an operation that failed, and answers 500
// internal_error without the detail, which could quote a secret.
func internalError(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		logger.ErrorContext(r.Context(), "operation failed", slog.String("route", r.Pattern), slog.Any("error", err))
		writeError(w, http.StatusInternalServerError, connectorsapi.InternalErrorCodeInternalError, "internal error")
	}
}

// Run serves the internal API on port until ctx is cancelled, then shuts down
// gracefully.
func Run(ctx context.Context, port int, callers Callers, logger *slog.Logger) error {
	listener, err := httpserver.Listen(ctx, port)
	if err != nil {
		return fmt.Errorf("connectors: %w", err)
	}
	if err := httpserver.Serve(ctx, listener, NewRouter(callers, logger), logger); err != nil {
		return fmt.Errorf("connectors: %w", err)
	}
	return nil
}
