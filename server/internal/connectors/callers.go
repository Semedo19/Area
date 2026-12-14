package connectors

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"area/server/internal/config"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/secret"
)

// Caller is a service allowed to call the connectors (ADR 0022), named as in
// the x-callers of the internal contract.
type Caller string

// The services that call the connectors (ADR 0005).
const (
	CallerAPI       Caller = "api"
	CallerScheduler Caller = "scheduler"
	CallerWorker    Caller = "worker"
)

// allowedCallers lists, for each operation of the internal contract, the
// services that may call it: its x-callers.
// TestInternalAPIAllowedCallersAreTheContractOnes keeps the two equal.
var allowedCallers = map[string][]Caller{
	"GetHealth":             {CallerAPI},
	"GetAbout":              {CallerAPI},
	"BuildAuthorizationURL": {CallerAPI},
	"LinkSubscription":      {CallerAPI},
	"ExecuteReaction":       {CallerWorker},
	"PollAction":            {CallerScheduler},
	"ValidateWorkflow":      {CallerAPI},
}

// callerToken pairs a calling service with its token.
type callerToken struct {
	caller Caller
	token  secret.Value
}

// Callers tells which service is calling from the token it presents.
type Callers struct {
	tokens []callerToken
}

// NewCallers returns the callers of the connectors with their tokens.
// config.LoadConnectors has checked that each one is set, long enough and
// unique.
func NewCallers(tokens config.CallerTokens) Callers {
	return Callers{tokens: []callerToken{
		{CallerAPI, tokens.API},
		{CallerScheduler, tokens.Scheduler},
		{CallerWorker, tokens.Worker},
	}}
}

// identify returns the service whose token is token. It compares token with
// every known token in constant time, so that the time of the answer does not
// tell which one is nearly right.
func (c Callers) identify(token string) (Caller, bool) {
	if token == "" {
		return "", false
	}
	var found Caller
	for _, known := range c.tokens {
		if subtle.ConstantTimeCompare([]byte(token), []byte(known.token.Reveal())) == 1 {
			found = known.caller
		}
	}
	return found, found != ""
}

// bearerToken returns the token of the Authorization header, or an empty
// string when the header is missing or of another scheme. The scheme name is
// case-insensitive (RFC 9110, section 11.1).
func bearerToken(r *http.Request) string {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return token
}

type callerKey struct{}

// authenticate is the first check of the internal API (ADR 0022). It runs
// before the request is read: a request without a known token gets 401,
// whatever its body. The calling service goes on in the context. A refusal is
// logged with the route, never with the token.
func authenticate(callers Callers, logger *slog.Logger) connectorsapi.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			caller, ok := callers.identify(bearerToken(r))
			if !ok {
				logger.WarnContext(r.Context(), "internal call refused: unknown caller", slog.String("route", r.Pattern))
				writeError(w, http.StatusUnauthorized, connectorsapi.InternalErrorCodeUnauthenticated,
					"missing or unknown caller token")
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, caller)))
		})
	}
}

// authorize is the strict middleware of the internal API (ADR 0022): it lets
// through only the callers that the operation allows. A refusal is logged
// with the operation and the caller.
func authorize(logger *slog.Logger) connectorsapi.StrictMiddlewareFunc {
	return func(next connectorsapi.StrictHandlerFunc, operationID string) connectorsapi.StrictHandlerFunc {
		allowed := allowedCallers[operationID]
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
			caller, _ := ctx.Value(callerKey{}).(Caller)
			if !slices.Contains(allowed, caller) {
				logger.WarnContext(ctx, "internal call refused: caller not allowed",
					slog.String("operation", operationID), slog.String("caller", string(caller)))
				writeError(w, http.StatusForbidden, connectorsapi.InternalErrorCodeCallerNotAllowed,
					"caller not allowed for this operation")
				return nil, nil
			}
			return next(ctx, w, r, request)
		}
	}
}

// writeError writes an error of the internal contract.
func writeError(w http.ResponseWriter, status int, code connectorsapi.InternalErrorCode, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(connectorsapi.InternalError{Code: code, Message: message})
}
