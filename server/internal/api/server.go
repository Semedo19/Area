package api

import (
	"context"
	"log/slog"

	"area/server/internal/auth"
	"area/server/internal/generated/publicapi"
	"area/server/internal/runs"
	"area/server/internal/subscriptions"
	"area/server/internal/workflows"
)

// Server implements every operation of the public contract
// (publicapi.StrictServerInterface, ADR 0015). Each feature replaces the
// method of its operations; until then, an operation answers 500
// internal_error, a response that the contract declares on every endpoint.
// The routes are therefore all mounted, and the compiler lists what a
// contract change adds. The features add their dependencies (database,
// connectors) as fields.
type Server struct {
	// accounts registers accounts and holds the sessions (#37).
	accounts *auth.Service
	// links runs the link flow of the services (#39).
	links *subscriptions.Service
	// workflows keeps and checks the workflows of the users (#42).
	workflows *workflows.Service
	// runs reads the history of the runs of the users (#73).
	runs *runs.Service
	// catalogue reads about.json from the connectors (#41).
	catalogue Catalogue
	// health checks the dependencies for GET /health (#67).
	health Health
	// webOrigin is the only Origin allowed to log in on the web, and to
	// send the session cookie on a request that changes data
	// (config.Config.WebOrigin).
	webOrigin string
	logger    *slog.Logger
}

// NewServer returns the operations of the API, on top of accounts, links,
// flows, history, catalogue and checks. With an empty webOrigin, the web
// client can neither log in nor change data.
func NewServer(accounts *auth.Service, links *subscriptions.Service, flows *workflows.Service, history *runs.Service, catalogue Catalogue, checks Health, webOrigin string, logger *slog.Logger) *Server {
	return &Server{
		accounts: accounts, links: links, workflows: flows, runs: history, catalogue: catalogue,
		health: checks, webOrigin: webOrigin, logger: logger,
	}
}

var _ publicapi.StrictServerInterface = (*Server)(nil)

// notImplemented is the answer of an operation that no feature implements yet.
var notImplemented = publicapi.InternalErrorJSONResponse{
	Code:    publicapi.ApiErrorCodeInternalError,
	Message: "not implemented yet",
}

func (*Server) ConfirmAccount(context.Context, publicapi.ConfirmAccountRequestObject) (publicapi.ConfirmAccountResponseObject, error) {
	return publicapi.ConfirmAccount500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) ResendConfirmation(context.Context, publicapi.ResendConfirmationRequestObject) (publicapi.ResendConfirmationResponseObject, error) {
	return publicapi.ResendConfirmation500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) ReplayRun(context.Context, publicapi.ReplayRunRequestObject) (publicapi.ReplayRunResponseObject, error) {
	return publicapi.ReplayRun500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) DeleteSubscription(context.Context, publicapi.DeleteSubscriptionRequestObject) (publicapi.DeleteSubscriptionResponseObject, error) {
	return publicapi.DeleteSubscription500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

// The OIDC login (#80, ADR 0029) is written by the next change: until then,
// its four operations answer 500 like any other one not written yet.

func (*Server) AuthorizeOidc(context.Context, publicapi.AuthorizeOidcRequestObject) (publicapi.AuthorizeOidcResponseObject, error) {
	return publicapi.AuthorizeOidc500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) OidcCallback(context.Context, publicapi.OidcCallbackRequestObject) (publicapi.OidcCallbackResponseObject, error) {
	return publicapi.OidcCallback500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) CompleteOidcSession(context.Context, publicapi.CompleteOidcSessionRequestObject) (publicapi.CompleteOidcSessionResponseObject, error) {
	return publicapi.CompleteOidcSession500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) CompleteOidcToken(context.Context, publicapi.CompleteOidcTokenRequestObject) (publicapi.CompleteOidcTokenResponseObject, error) {
	return publicapi.CompleteOidcToken500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}
