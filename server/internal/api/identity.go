package api

import (
	"context"
	"errors"
	"log/slog"

	"area/server/internal/auth"
	"area/server/internal/generated/publicapi"
	"area/server/internal/oidc"
)

// The link of an OIDC identity to the account of the session (ADR 0034).

var (
	accountAlreadyLinked = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeAccountAlreadyLinked, Message: "the account already has an identity of the provider",
	}
	identityAlreadyLinked = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeIdentityAlreadyLinked, Message: "this identity already logs into another account",
	}
	wrongPassword = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeInvalidCredentials, Message: "wrong password",
	}
)

// AuthorizeIdentityLink opens the link of an identity, once the password of the
// account is checked, and returns the address of the login page of the
// provider.
func (s *Server) AuthorizeIdentityLink(ctx context.Context, request publicapi.AuthorizeIdentityLinkRequestObject) (publicapi.AuthorizeIdentityLinkResponseObject, error) {
	if s.oidc == nil {
		return publicapi.AuthorizeIdentityLink404JSONResponse{OidcNotConfiguredJSONResponse: publicapi.OidcNotConfiguredJSONResponse(oidcNotConfigured)}, nil
	}
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	client := oidc.Client(request.Body.Client)
	if client != oidc.ClientWeb && client != oidc.ClientMobile {
		return publicapi.AuthorizeIdentityLink400JSONResponse{BadRequestJSONResponse: badRequest("unknown client")}, nil
	}
	address, err := s.oidc.AuthorizeLink(ctx, session.Account, client, request.Body.Password)
	switch {
	case errors.Is(err, oidc.ErrWebClientNotConfigured):
		return publicapi.AuthorizeIdentityLink400JSONResponse{
			BadRequestJSONResponse: badRequest("this server cannot send the browser back to the web client"),
		}, nil
	case errors.Is(err, auth.ErrInvalidCredentials):
		return publicapi.AuthorizeIdentityLink401JSONResponse{Body: wrongPassword}, nil
	case errors.Is(err, auth.ErrAccountLinked):
		return publicapi.AuthorizeIdentityLink409JSONResponse(accountAlreadyLinked), nil
	case errors.Is(err, oidc.ErrUnavailable):
		s.logger.WarnContext(ctx, "cannot start the link of an identity", slog.Any("error", err))
		return publicapi.AuthorizeIdentityLink503JSONResponse{
			IdentityProviderUnavailableJSONResponse: publicapi.IdentityProviderUnavailableJSONResponse(identityProviderUnavailable),
		}, nil
	case err != nil:
		return nil, err
	}
	return publicapi.AuthorizeIdentityLink200JSONResponse{AuthorizationUrl: address}, nil
}

// CompleteIdentityLink ends the link that the account of the session opened.
func (s *Server) CompleteIdentityLink(ctx context.Context, request publicapi.CompleteIdentityLinkRequestObject) (publicapi.CompleteIdentityLinkResponseObject, error) {
	if s.oidc == nil {
		return publicapi.CompleteIdentityLink404JSONResponse{OidcNotConfiguredJSONResponse: publicapi.OidcNotConfiguredJSONResponse(oidcNotConfigured)}, nil
	}
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body.Code == "" {
		return publicapi.CompleteIdentityLink400JSONResponse(badRequest("missing code")), nil
	}
	err = s.oidc.CompleteLink(ctx, session.Account, request.Body.State, request.Body.Code)
	switch {
	case errors.Is(err, oidc.ErrInvalidState):
		return publicapi.CompleteIdentityLink400JSONResponse(invalidOIDCState), nil
	case errors.Is(err, oidc.ErrRejected):
		// The reason stays in the logs: it may name a claim, never a token.
		s.logger.WarnContext(ctx, "the link of an identity was refused", slog.Any("error", err))
		return publicapi.CompleteIdentityLink400JSONResponse(oidcRejected), nil
	case errors.Is(err, auth.ErrIdentityTaken):
		return publicapi.CompleteIdentityLink409JSONResponse(identityAlreadyLinked), nil
	case errors.Is(err, auth.ErrAccountLinked):
		return publicapi.CompleteIdentityLink409JSONResponse(accountAlreadyLinked), nil
	case errors.Is(err, oidc.ErrUnavailable):
		s.logger.WarnContext(ctx, "cannot end the link of an identity", slog.Any("error", err))
		return publicapi.CompleteIdentityLink503JSONResponse{
			IdentityProviderUnavailableJSONResponse: publicapi.IdentityProviderUnavailableJSONResponse(identityProviderUnavailable),
		}, nil
	case err != nil:
		return nil, err
	}
	return publicapi.CompleteIdentityLink204Response{}, nil
}

// identityLinked tells GET /me whether the account has an identity, false
// without a provider.
func (s *Server) identityLinked(ctx context.Context, account auth.Account) (bool, error) {
	if s.oidc == nil {
		return false, nil
	}
	return s.oidc.Linked(ctx, account)
}
