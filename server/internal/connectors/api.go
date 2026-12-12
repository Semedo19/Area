package connectors

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"area/server/internal/generated/connectorsapi"
	"area/server/internal/httpserver"
	"area/server/internal/node"
)

// BaseURL is the prefix of every route of the internal API, the servers entry
// of server/contracts/connectors.yaml.
const BaseURL = "/internal"

// MaxBodyBytes bounds the body of a request. The largest body of the internal
// contract is a workflow to validate, which the API has read in at most 1 MiB
// (api.MaxBodyBytes). Encoded again, it can grow up to six times: JSON writes
// < as <. The other bodies, a link request and the params of a
// REAction, stay far below.
const MaxBodyBytes = 8 << 20

// Server implements every operation of the internal contract
// (connectorsapi.StrictServerInterface). The operation that polls an Action
// (#49) comes with its ticket.
type Server struct {
	// registry holds the node types of every service.
	registry *node.Registry
	// providers are the services linked through OAuth2, by catalogue id.
	providers map[string]OAuth2Provider
	// credentials turn a Subscription into the client of a node, by
	// catalogue id.
	credentials map[string]Credential
	store       SubscriptionStore
	// client is the bounded client of the calls to third-party services
	// (internal/outbound, #47).
	client *http.Client
	logger *slog.Logger
	now    func() time.Time
}

var _ connectorsapi.StrictServerInterface = (*Server)(nil)

// NewServer returns the operations of the connectors: registry runs the node
// types, providers link their services, credentials give their nodes the
// tokens of the subscriptions that store keeps, client calls the services.
func NewServer(registry *node.Registry, providers map[string]OAuth2Provider, credentials map[string]Credential,
	store SubscriptionStore, client *http.Client, logger *slog.Logger,
) *Server {
	return &Server{
		registry: registry, providers: providers, credentials: credentials, store: store, client: client,
		logger: logger, now: time.Now,
	}
}

// GetHealth answers as soon as the service serves requests (SYS-HEALTH).
func (*Server) GetHealth(context.Context, connectorsapi.GetHealthRequestObject) (connectorsapi.GetHealthResponseObject, error) {
	return connectorsapi.GetHealth200JSONResponse{Status: connectorsapi.Ok}, nil
}

// NewRouter returns the HTTP handler of the internal API: every operation of
// the internal contract, behind the caller checks of ADR 0022, on a standard
// *http.ServeMux (ADR 0015).
//
// Once the ServeMux has routed a request, the token is checked first, then the
// body is bounded and read, and last the caller is matched against the
// x-callers of the operation.
func NewRouter(callers Callers, server *Server, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	operations := connectorsapi.NewStrictHandlerWithOptions(server,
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
func Run(ctx context.Context, port int, callers Callers, server *Server, logger *slog.Logger) error {
	listener, err := httpserver.Listen(ctx, port)
	if err != nil {
		return fmt.Errorf("connectors: %w", err)
	}
	if err := httpserver.Serve(ctx, listener, NewRouter(callers, server, logger), logger); err != nil {
		return fmt.Errorf("connectors: %w", err)
	}
	return nil
}
