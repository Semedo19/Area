package connectors

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"regexp"

	"github.com/google/uuid"

	"area/server/internal/generated/connectorsapi"
)

// The checks of the link operations (contract, RFC 7636).
var (
	challengePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	verifierPattern  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

// BuildAuthorizationURL builds the address of the consent page of a service,
// first step of a link (ADR 0016). It stores nothing.
func (s *Server) BuildAuthorizationURL(_ context.Context, request connectorsapi.BuildAuthorizationURLRequestObject) (connectorsapi.BuildAuthorizationURLResponseObject, error) {
	body := request.Body
	if body == nil || body.State == "" || !challengePattern.MatchString(body.CodeChallenge) || !absoluteHTTP(body.RedirectUri) {
		return connectorsapi.BuildAuthorizationURL400JSONResponse{
			InvalidRequestJSONResponse: connectorsapi.InvalidRequestJSONResponse(failure(connectorsapi.InternalErrorCodeInvalidRequest,
				"a state, a code challenge of 43 base64url characters and an absolute callback address are required")),
		}, nil
	}
	provider, ok := s.providers[request.Service]
	if !ok {
		return connectorsapi.BuildAuthorizationURL404JSONResponse{UnknownServiceJSONResponse: unknownService}, nil
	}
	if !provider.configured() {
		return connectorsapi.BuildAuthorizationURL503JSONResponse{ServiceNotConfiguredJSONResponse: notConfigured}, nil
	}
	address, err := provider.consentURL(body.State, body.CodeChallenge, body.RedirectUri)
	if err != nil {
		return nil, err
	}
	return connectorsapi.BuildAuthorizationURL200JSONResponse{AuthorizationUrl: address}, nil
}

// LinkSubscription exchanges the code of a user, then records the
// Subscription with its tokens, last step of a link (ADR 0016). It never
// returns a token.
func (s *Server) LinkSubscription(ctx context.Context, request connectorsapi.LinkSubscriptionRequestObject) (connectorsapi.LinkSubscriptionResponseObject, error) {
	body := request.Body
	if body == nil || body.UserId == uuid.Nil || body.Code == "" || !verifierPattern.MatchString(body.CodeVerifier) ||
		!absoluteHTTP(body.RedirectUri) {
		return connectorsapi.LinkSubscription400JSONResponse(failure(connectorsapi.InternalErrorCodeInvalidRequest,
			"a user, a code, a PKCE verifier and an absolute callback address are required")), nil
	}
	provider, ok := s.providers[request.Service]
	if !ok {
		return connectorsapi.LinkSubscription404JSONResponse{UnknownServiceJSONResponse: unknownService}, nil
	}
	if !provider.configured() {
		return connectorsapi.LinkSubscription503JSONResponse{ServiceNotConfiguredJSONResponse: notConfigured}, nil
	}

	tokens, err := provider.exchange(ctx, s.client, body.Code, body.CodeVerifier, body.RedirectUri, s.now())
	switch {
	case errors.Is(err, errScopeMissing):
		s.logger.InfoContext(ctx, "link: the user did not grant every scope", slog.String("service", request.Service))
		return connectorsapi.LinkSubscription400JSONResponse(failure(connectorsapi.InternalErrorCodeCodeRejected,
			"the user did not grant every permission")), nil
	case errors.Is(err, errCodeRejected), errors.Is(err, errRequestRejected):
		// A request refused at the link is answered as before #82: the user
		// may try again, and nothing is stored.
		return connectorsapi.LinkSubscription400JSONResponse(failure(connectorsapi.InternalErrorCodeCodeRejected,
			"the service refuses the code")), nil
	case errors.Is(err, errProviderUnavailable), errors.Is(err, errRateLimited):
		s.logger.WarnContext(ctx, "link: the service did not answer the exchange",
			slog.String("service", request.Service), slog.Any("error", err))
		return connectorsapi.LinkSubscription502JSONResponse(failure(connectorsapi.InternalErrorCodeProviderUnavailable,
			"the service did not answer the exchange")), nil
	case errors.Is(err, errClientRejected):
		s.logger.ErrorContext(ctx, "link: the service refuses the client of this server",
			slog.String("service", request.Service), slog.Any("error", err))
		return connectorsapi.LinkSubscription503JSONResponse{ServiceNotConfiguredJSONResponse: notConfigured}, nil
	case err != nil:
		return nil, err
	}

	state, err := s.store.Link(ctx, uuid.UUID(body.UserId), request.Service, tokens)
	if err != nil {
		return nil, err
	}
	return connectorsapi.LinkSubscription200JSONResponse{
		Service: request.Service, State: connectorsapi.SubscriptionState(state),
	}, nil
}

// The answers of the link operations about the service.
var (
	unknownService = connectorsapi.UnknownServiceJSONResponse(failure(connectorsapi.InternalErrorCodeUnknownService,
		"no service of the catalogue is linked through OAuth2 with this id"))
	notConfigured = connectorsapi.ServiceNotConfiguredJSONResponse(failure(connectorsapi.InternalErrorCodeServiceNotConfigured,
		"the OAuth2 client of this service is not set, or the service refuses it"))
)

// failure is an error of the internal contract.
func failure(code connectorsapi.InternalErrorCode, message string) connectorsapi.InternalError {
	return connectorsapi.InternalError{Code: code, Message: message}
}

// absoluteHTTP reports whether raw is an absolute http or https address.
func absoluteHTTP(raw string) bool {
	address, err := url.Parse(raw)
	return err == nil && (address.Scheme == "http" || address.Scheme == "https") && address.Host != ""
}
