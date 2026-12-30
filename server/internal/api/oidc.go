package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"area/server/internal/auth"
	"area/server/internal/generated/publicapi"
	"area/server/internal/oidc"
)

// OIDCLogin runs the OIDC login (oidc.Service, ADR 0029), and the link of an
// identity to an account (ADR 0034).
type OIDCLogin interface {
	Authorize(ctx context.Context, client oidc.Client) (address, binding string, err error)
	Callback(ctx context.Context, state, code, oauthError string) (string, error)
	Complete(ctx context.Context, client oidc.Client, state, code, binding, previous string) (string, error)
	AuthorizeLink(ctx context.Context, account auth.Account, client oidc.Client, password string) (address string, err error)
	CompleteLink(ctx context.Context, account auth.Account, state, code string) error
	Linked(ctx context.Context, account auth.Account) (bool, error)
}

// bindingCookie carries the binding secret of a web login (ADR 0029). Its
// path covers the OIDC operations only.
const (
	bindingCookie     = "area_oidc"
	bindingCookiePath = BaseURL + "/auth/oidc"
)

// The answers of the OIDC login that the contract names.
var (
	oidcNotConfigured = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeNotFound, Message: "no OIDC provider on this server: log in with a password",
	}
	identityProviderUnavailable = publicapi.ApiError{
		Code:    publicapi.ApiErrorCodeIdentityProviderUnavailable,
		Message: "the identity provider cannot be reached now, try again later or log in with a password",
	}
	invalidOIDCState = publicapi.ApiError{
		Code:    publicapi.ApiErrorCodeInvalidOauthState,
		Message: "unknown, expired or already used state, or not opened by this client",
	}
	oidcRejected = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeOauthExchangeFailed, Message: "the identity provider refused the login",
	}
	emailAlreadyRegistered = publicapi.ApiError{
		Code:    publicapi.ApiErrorCodeEmailAlreadyRegistered,
		Message: "an account already has this address: log in with its password",
	}
	originNotAllowed = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeOriginNotAllowed, Message: "origin not allowed",
	}
)

// browser is what the middleware reads from the request of a web OIDC
// operation, for its handler, which sees only the body.
type browser struct {
	originAllowed bool
	// binding is the value of the cookie area_oidc, or empty.
	binding string
	// session is the value of the cookie area_session, or empty: a web login
	// replaces that session.
	session string
}

type browserKey struct{}

func browserFrom(ctx context.Context) browser {
	b, _ := ctx.Value(browserKey{}).(browser)
	return b
}

// withBrowser is the middleware of the OIDC operations that the web client
// calls from its page.
func (s *Server) withBrowser(next publicapi.StrictHandlerFunc) publicapi.StrictHandlerFunc {
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		b := browser{originAllowed: s.originAllowed(r)}
		if cookie, err := r.Cookie(bindingCookie); err == nil {
			b.binding = cookie.Value
		}
		if cookie, err := r.Cookie(sessionCookie); err == nil {
			b.session = cookie.Value
		}
		return next(context.WithValue(ctx, browserKey{}, b), w, r, request)
	}
}

// AuthorizeOidc opens an OIDC login, and returns the address of the login page
// of the provider, with the binding secret: in a cookie for the web, in the
// body for the mobile client.
func (s *Server) AuthorizeOidc(ctx context.Context, request publicapi.AuthorizeOidcRequestObject) (publicapi.AuthorizeOidcResponseObject, error) {
	if s.oidc == nil {
		return publicapi.AuthorizeOidc404JSONResponse{OidcNotConfiguredJSONResponse: publicapi.OidcNotConfiguredJSONResponse(oidcNotConfigured)}, nil
	}
	client := oidc.Client(request.Body.Client)
	if client != oidc.ClientWeb && client != oidc.ClientMobile {
		return publicapi.AuthorizeOidc400JSONResponse{BadRequestJSONResponse: badRequest("unknown client")}, nil
	}
	// Without this check, another site could start a login whose cookie the
	// browser keeps (contract, POST /auth/oidc/authorize).
	if client == oidc.ClientWeb && !browserFrom(ctx).originAllowed {
		return publicapi.AuthorizeOidc403JSONResponse{ForbiddenJSONResponse: publicapi.ForbiddenJSONResponse(originNotAllowed)}, nil
	}
	address, binding, err := s.oidc.Authorize(ctx, client)
	switch {
	case errors.Is(err, oidc.ErrWebClientNotConfigured):
		return publicapi.AuthorizeOidc400JSONResponse{
			BadRequestJSONResponse: badRequest("this server cannot send the browser back to the web client"),
		}, nil
	case errors.Is(err, oidc.ErrUnavailable):
		s.logger.WarnContext(ctx, "cannot start an OIDC login", slog.Any("error", err))
		return publicapi.AuthorizeOidc503JSONResponse{
			IdentityProviderUnavailableJSONResponse: publicapi.IdentityProviderUnavailableJSONResponse(identityProviderUnavailable),
		}, nil
	case err != nil:
		return nil, err
	}
	answer := publicapi.AuthorizeOidc200JSONResponse{Body: publicapi.OidcAuthorization{AuthorizationUrl: address}}
	if client == oidc.ClientWeb {
		cookie := bindingCookieHeader(binding)
		answer.Headers.SetCookie = &cookie
	} else {
		answer.Body.Binding = &binding
	}
	return answer, nil
}

// OidcCallback sends the browser back to the client that opened the login or
// the link, with the outcome of the login page in the fragment. It logs nobody
// in and links nothing: the client ends a login with its binding secret (ADR
// 0029), a link with its session (ADR 0034).
func (s *Server) OidcCallback(ctx context.Context, request publicapi.OidcCallbackRequestObject) (publicapi.OidcCallbackResponseObject, error) {
	if s.oidc == nil {
		return publicapi.OidcCallback404JSONResponse{OidcNotConfiguredJSONResponse: publicapi.OidcNotConfiguredJSONResponse(oidcNotConfigured)}, nil
	}
	location, err := s.oidc.Callback(ctx, request.Params.State, valueOf(request.Params.Code), valueOf(request.Params.Error))
	if errors.Is(err, oidc.ErrInvalidState) {
		return publicapi.OidcCallback400JSONResponse(invalidOIDCState), nil
	}
	if err != nil {
		return nil, err
	}
	return publicapi.OidcCallback302Response{Headers: publicapi.OidcCallback302ResponseHeaders{Location: &location}}, nil
}

// CompleteOidcSession ends a web login: the session goes in the cookie, as
// for POST /auth/session, and replaces the one the browser had.
func (s *Server) CompleteOidcSession(ctx context.Context, request publicapi.CompleteOidcSessionRequestObject) (publicapi.CompleteOidcSessionResponseObject, error) {
	if s.oidc == nil {
		return publicapi.CompleteOidcSession404JSONResponse{OidcNotConfiguredJSONResponse: publicapi.OidcNotConfiguredJSONResponse(oidcNotConfigured)}, nil
	}
	b := browserFrom(ctx)
	if !b.originAllowed {
		return publicapi.CompleteOidcSession403JSONResponse(originNotAllowed), nil
	}
	token, err := s.completeOIDC(ctx, oidc.ClientWeb, request.Body.State, request.Body.Code, b.binding, b.session)
	if err != nil {
		return completeSessionFailure(err)
	}
	cookie := sessionCookieHeader(token)
	return publicapi.CompleteOidcSession204Response{
		Headers: publicapi.CompleteOidcSession204ResponseHeaders{SetCookie: &cookie},
	}, nil
}

// CompleteOidcToken ends a mobile login: the token of the session goes in the
// body, as for POST /auth/token.
func (s *Server) CompleteOidcToken(ctx context.Context, request publicapi.CompleteOidcTokenRequestObject) (publicapi.CompleteOidcTokenResponseObject, error) {
	if s.oidc == nil {
		return publicapi.CompleteOidcToken404JSONResponse{OidcNotConfiguredJSONResponse: publicapi.OidcNotConfiguredJSONResponse(oidcNotConfigured)}, nil
	}
	body := request.Body
	token, err := s.completeOIDC(ctx, oidc.ClientMobile, body.State, body.Code, body.Binding, "")
	if err != nil {
		return completeTokenFailure(err)
	}
	return publicapi.CompleteOidcToken200JSONResponse{Token: token}, nil
}

// failure is how the end of a login failed, in the words of the contract.
type failure struct {
	status int
	answer publicapi.ApiError
}

// completeOIDC ends a login, and turns its known errors into a *failure.
func (s *Server) completeOIDC(ctx context.Context, client oidc.Client, state, code, binding, previous string) (string, error) {
	if code == "" {
		return "", &failure{http.StatusBadRequest, publicapi.ApiError(badRequest("missing code"))}
	}
	token, err := s.oidc.Complete(ctx, client, state, code, binding, previous)
	switch {
	case err == nil:
		return token, nil
	case errors.Is(err, oidc.ErrInvalidState):
		return "", &failure{http.StatusBadRequest, invalidOIDCState}
	case errors.Is(err, oidc.ErrRejected):
		// The reason stays in the logs: it may name a claim, never a token.
		s.logger.WarnContext(ctx, "the OIDC login was refused", slog.Any("error", err))
		return "", &failure{http.StatusBadRequest, oidcRejected}
	case errors.Is(err, oidc.ErrUnavailable):
		s.logger.WarnContext(ctx, "cannot end an OIDC login", slog.Any("error", err))
		return "", &failure{http.StatusServiceUnavailable, identityProviderUnavailable}
	case errors.Is(err, auth.ErrEmailTaken):
		return "", &failure{http.StatusConflict, emailAlreadyRegistered}
	default:
		return "", err
	}
}

func completeSessionFailure(err error) (publicapi.CompleteOidcSessionResponseObject, error) {
	var f *failure
	if !errors.As(err, &f) {
		return nil, err
	}
	switch f.status {
	case http.StatusConflict:
		return publicapi.CompleteOidcSession409JSONResponse{ConflictJSONResponse: publicapi.ConflictJSONResponse(f.answer)}, nil
	case http.StatusServiceUnavailable:
		return publicapi.CompleteOidcSession503JSONResponse{
			IdentityProviderUnavailableJSONResponse: publicapi.IdentityProviderUnavailableJSONResponse(f.answer),
		}, nil
	default:
		return publicapi.CompleteOidcSession400JSONResponse{
			OidcCompletionRefusedJSONResponse: publicapi.OidcCompletionRefusedJSONResponse(f.answer),
		}, nil
	}
}

func completeTokenFailure(err error) (publicapi.CompleteOidcTokenResponseObject, error) {
	var f *failure
	if !errors.As(err, &f) {
		return nil, err
	}
	switch f.status {
	case http.StatusConflict:
		return publicapi.CompleteOidcToken409JSONResponse{ConflictJSONResponse: publicapi.ConflictJSONResponse(f.answer)}, nil
	case http.StatusServiceUnavailable:
		return publicapi.CompleteOidcToken503JSONResponse{
			IdentityProviderUnavailableJSONResponse: publicapi.IdentityProviderUnavailableJSONResponse(f.answer),
		}, nil
	default:
		return publicapi.CompleteOidcToken400JSONResponse{
			OidcCompletionRefusedJSONResponse: publicapi.OidcCompletionRefusedJSONResponse(f.answer),
		}, nil
	}
}

func (f *failure) Error() string { return string(f.answer.Code) }

// bindingCookieHeader is the Set-Cookie value that gives the binding secret
// to the web client (contract, POST /auth/oidc/authorize). It lives as long
// as the login may take, and is not removed at its end: its state is used
// once.
func bindingCookieHeader(binding string) string {
	return (&http.Cookie{
		Name:     bindingCookie,
		Value:    binding,
		Path:     bindingCookiePath,
		MaxAge:   int(oidc.LoginTTL / time.Second),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}).String()
}
