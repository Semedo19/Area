package api

import (
	"context"
	"log/slog"
	"net/netip"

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
	// accounts registers accounts and holds the sessions (#37, #79).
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
	// oidc runs the OIDC login (#80), nil when no provider is configured.
	oidc OIDCLogin
	// webOrigin is the only Origin allowed to log in on the web, and to
	// send the session cookie on a request that changes data
	// (config.Config.WebOrigin).
	webOrigin string
	// limits bounds the attempts on the public operations (#196).
	limits *attemptLimits
	logger *slog.Logger
}

// NewServer returns the operations of the API, on top of accounts, links,
// flows, history, catalogue, checks and login, nil without an OIDC provider.
// With an empty webOrigin, the web client can neither log in nor change data.
// The attempts are limited per client address, which X-Forwarded-For gives
// behind trustedProxies.
func NewServer(accounts *auth.Service, links *subscriptions.Service, flows *workflows.Service, history *runs.Service,
	catalogue Catalogue, checks Health, login OIDCLogin, webOrigin string, trustedProxies []netip.Prefix, logger *slog.Logger,
) *Server {
	return &Server{
		accounts: accounts, links: links, workflows: flows, runs: history, catalogue: catalogue,
		health: checks, oidc: login, webOrigin: webOrigin,
		limits: newAttemptLimits(trustedProxies), logger: logger,
	}
}

var _ publicapi.StrictServerInterface = (*Server)(nil)

// notImplemented is the answer of an operation that no feature implements yet.
var notImplemented = publicapi.InternalErrorJSONResponse{
	Code:    publicapi.ApiErrorCodeInternalError,
	Message: "not implemented yet",
}

func (*Server) ReplayRun(context.Context, publicapi.ReplayRunRequestObject) (publicapi.ReplayRunResponseObject, error) {
	return publicapi.ReplayRun500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

// The administration area (ADR 0035, #130 to #133).

func (*Server) AdminListUsers(context.Context, publicapi.AdminListUsersRequestObject) (publicapi.AdminListUsersResponseObject, error) {
	return publicapi.AdminListUsers500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) AdminUpdateUser(context.Context, publicapi.AdminUpdateUserRequestObject) (publicapi.AdminUpdateUserResponseObject, error) {
	return publicapi.AdminUpdateUser500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) AdminListUserWorkflows(context.Context, publicapi.AdminListUserWorkflowsRequestObject) (publicapi.AdminListUserWorkflowsResponseObject, error) {
	return publicapi.AdminListUserWorkflows500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) AdminListServices(context.Context, publicapi.AdminListServicesRequestObject) (publicapi.AdminListServicesResponseObject, error) {
	return publicapi.AdminListServices500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) AdminUpdateService(context.Context, publicapi.AdminUpdateServiceRequestObject) (publicapi.AdminUpdateServiceResponseObject, error) {
	return publicapi.AdminUpdateService500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) AdminListAudit(context.Context, publicapi.AdminListAuditRequestObject) (publicapi.AdminListAuditResponseObject, error) {
	return publicapi.AdminListAudit500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) DeleteSubscription(context.Context, publicapi.DeleteSubscriptionRequestObject) (publicapi.DeleteSubscriptionResponseObject, error) {
	return publicapi.DeleteSubscription500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}
