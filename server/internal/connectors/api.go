package connectors

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"area/server/internal/generated/connectorsapi"
	"area/server/internal/httpserver"
)

// BaseURL is the prefix of every route of the internal API, the servers entry
// of server/contracts/connectors.yaml.
const BaseURL = "/internal"

// MaxBodyBytes bounds the body of a request. The largest body of the
// internal contract, a link request, stays far below.
const MaxBodyBytes = 64 << 10

// Server implements every operation of the internal contract
// (connectorsapi.StrictServerInterface). The business operations come with
// their tickets: linking a service (#39), polling an Action (#49), running a
// REAction (#48). Until its ticket writes it, an operation answers 500
// internal_error, a response that the contract declares on every operation.
type Server struct{}

var _ connectorsapi.StrictServerInterface = Server{}

// notImplemented is the answer of an operation that no ticket implements yet.
var notImplemented = connectorsapi.InternalErrorJSONResponse{
	Code:    connectorsapi.InternalErrorCodeInternalError,
	Message: "not implemented yet",
}

// GetHealth answers as soon as the service serves requests (SYS-HEALTH).
func (Server) GetHealth(context.Context, connectorsapi.GetHealthRequestObject) (connectorsapi.GetHealthResponseObject, error) {
	return connectorsapi.GetHealth200JSONResponse{Status: connectorsapi.Ok}, nil
}

// BuildAuthorizationURL builds the address of the consent page of a service
// (#39).
func (Server) BuildAuthorizationURL(context.Context, connectorsapi.BuildAuthorizationURLRequestObject) (connectorsapi.BuildAuthorizationURLResponseObject, error) {
	return connectorsapi.BuildAuthorizationURL500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

// LinkSubscription exchanges the authorization code and records the
// Subscription (#39).
func (Server) LinkSubscription(context.Context, connectorsapi.LinkSubscriptionRequestObject) (connectorsapi.LinkSubscriptionResponseObject, error) {
	return connectorsapi.LinkSubscription500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

// NewRouter returns the HTTP handler of the internal API: every operation of
// the internal contract, behind the caller checks of ADR 0022, on a standard
// *http.ServeMux (ADR 0015).
//
// Once the ServeMux has routed a request, the token is checked first, then the
// body is bounded and read, and last the caller is matched against the
// x-callers of the operation.
func NewRouter(callers Callers, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	operations := connectorsapi.NewStrictHandlerWithOptions(Server{},
		[]connectorsapi.StrictMiddlewareFunc{authorize(logger)},
		connectorsapi.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  invalidRequest,
			ResponseErrorHandlerFunc: internalError(logger),
		})
	connectorsapi.HandlerWithOptions(operations, connectorsapi.StdHTTPServerOptions{
		BaseURL:    BaseURL,
		BaseRouter: mux,
		// The last middleware of the list runs first.
		Middlewares:      []connectorsapi.MiddlewareFunc{boundBody, authenticate(callers, logger)},
		ErrorHandlerFunc: invalidRequest,
	})
	return httpserver.Wrap(mux, logger)
}

// boundBody limits the body of a request to MaxBodyBytes: a larger one fails
// to decode, and answers 400 invalid_request.
func boundBody(next http.Handler) http.Handler {
	return http.MaxBytesHandler(next, MaxBodyBytes)
}

// invalidRequest handles a request that the generated code cannot read: a
// path parameter of the wrong format, or a body that is not the JSON of the
// contract (400 invalid_request). The message never quotes the request.
func invalidRequest(w http.ResponseWriter, _ *http.Request, err error) {
	message := "invalid request body"
	var format *connectorsapi.InvalidParamFormatError
	if errors.As(err, &format) {
		message = "invalid parameter " + format.ParamName
	}
	writeError(w, http.StatusBadRequest, connectorsapi.InternalErrorCodeInvalidRequest, message)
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
