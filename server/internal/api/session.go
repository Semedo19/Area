package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"area/server/internal/auth"
	"area/server/internal/generated/publicapi"
)

// sessionCookie is the cookie of the web session, named by the cookie
// security scheme of the contract.
const sessionCookie = "area_session"

// publicOperations need no session: the operations declared with
// `security: []` in the contract. TestPublicOperationsAreTheContractOnes
// keeps the two lists equal. Every other operation answers 401 without a
// valid session.
var publicOperations = map[string]bool{
	"Register":             true,
	"ConfirmAccount":       true,
	"ResendConfirmation":   true,
	"CreateSession":        true,
	"CreateToken":          true,
	"AuthorizeOidc":        true,
	"OidcCallback":         true,
	"CompleteOidcSession":  true,
	"CompleteOidcToken":    true,
	"GetAbout":             true,
	"SubscriptionCallback": true,
	"GetHealth":            true,
}

// currentSession is the session that authenticated a request.
type currentSession struct {
	auth.Session
	// viaCookie: the session came in the cookie of the web client, not in
	// the Authorization header of the mobile one.
	viaCookie bool
}

type sessionKey struct{}

// sessionFrom returns the session of an operation that is not public. The
// middleware guarantees one; its absence is a bug, reported as such.
func sessionFrom(ctx context.Context) (currentSession, error) {
	session, ok := ctx.Value(sessionKey{}).(currentSession)
	if !ok {
		return currentSession{}, errors.New("no session in the context of a protected operation")
	}
	return session, nil
}

// previousTokenKey holds, during a web login, the token of the cookie the
// browser already sent, if any.
type previousTokenKey struct{}

// previousToken returns the token of the cookie a browser sent when it logged
// in, or an empty string.
func previousToken(ctx context.Context) string {
	token, _ := ctx.Value(previousTokenKey{}).(string)
	return token
}

// authenticate is the strict middleware of the sessions (ADR 0008). It runs
// once the request has been read: a request that does not follow the
// contract is refused with 400 before its session is looked at.
func (s *Server) authenticate(next publicapi.StrictHandlerFunc, operationID string) publicapi.StrictHandlerFunc {
	if operationID == "CreateSession" {
		// Without this check, another site could log the browser into an
		// account of its choice (contract, POST /auth/session).
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
			if !s.originAllowed(r) {
				writeAPIError(w, http.StatusForbidden, publicapi.ApiErrorCodeOriginNotAllowed, "origin not allowed")
				return nil, nil
			}
			// The new cookie replaces this one: CreateSession ends its session.
			if cookie, err := r.Cookie(sessionCookie); err == nil {
				ctx = context.WithValue(ctx, previousTokenKey{}, cookie.Value)
			}
			return next(ctx, w, r, request)
		}
	}
	if operationID == "AuthorizeOidc" || operationID == "CompleteOidcSession" {
		// Called by the web client from its page: its handler checks the
		// Origin and reads the cookies (ADR 0029).
		return s.withBrowser(next)
	}
	if publicOperations[operationID] {
		return next
	}
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		token, viaCookie, ok := sessionToken(r)
		if !ok {
			writeAPIError(w, http.StatusBadRequest, publicapi.ApiErrorCodeInvalidRequest,
				"send the session either in the cookie or in the Authorization header, not both")
			return nil, nil
		}
		if viaCookie && changesData(r) && !s.originAllowed(r) {
			writeAPIError(w, http.StatusForbidden, publicapi.ApiErrorCodeOriginNotAllowed, "origin not allowed")
			return nil, nil
		}
		session, err := s.accounts.Authenticate(ctx, token)
		if errors.Is(err, auth.ErrUnauthenticated) {
			// A refused cookie is of no more use: the browser forgets it
			// instead of sending it until its Max-Age (contract, Unauthorized).
			if viaCookie {
				w.Header().Set("Set-Cookie", clearedSessionCookieHeader())
			}
			writeAPIError(w, http.StatusUnauthorized, publicapi.ApiErrorCodeUnauthenticated, "no valid session")
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		ctx = context.WithValue(ctx, sessionKey{}, currentSession{Session: session, viaCookie: viaCookie})
		return next(ctx, w, r.WithContext(ctx), request)
	}
}

// sessionToken returns the token of a request, from the cookie or from the
// Authorization header, and whether it came in the cookie. It returns false
// when both are present: a request never acts with two sessions (contract).
// A missing token, or a header that is not Bearer, gives an empty token,
// which Authenticate refuses.
func sessionToken(r *http.Request) (token string, viaCookie, ok bool) {
	cookie, cookieErr := r.Cookie(sessionCookie)
	header := r.Header.Get("Authorization")
	switch {
	case cookieErr == nil && header != "":
		return "", false, false
	case cookieErr == nil:
		return cookie.Value, true, true
	default:
		// The scheme name is case-insensitive (RFC 9110, section 11.1).
		scheme, value, _ := strings.Cut(header, " ")
		if !strings.EqualFold(scheme, "Bearer") {
			return "", false, true
		}
		return value, false, true
	}
}

// changesData reports whether r is a request that must carry an allowed
// Origin when it comes with the cookie: POST, PUT and DELETE in the contract.
// Any method but a read counts, so that an operation added with another
// method, PATCH for example, is not left out.
func changesData(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

// originAllowed reports whether the Origin header of r is the web client.
// With no web origin configured, none is.
func (s *Server) originAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return s.webOrigin != "" && strings.EqualFold(origin, s.webOrigin)
}

// sessionCookieHeader is the Set-Cookie value that gives token to the web
// client (contract, POST /auth/session). Path=/api: the browser sends it to
// the API only, never to the web server with the static files. Max-Age is the
// longest life of a session (auth.MaxLifetime): the cookie outlives the
// browser, and the server still refuses it once its session has expired,
// sooner when unused (auth.IdleTimeout).
func sessionCookieHeader(token string) string {
	return (&http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     BaseURL,
		MaxAge:   int(auth.MaxLifetime / time.Second),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}).String()
}

// clearedSessionCookieHeader is the Set-Cookie value that removes the
// cookie of the web client (contract, DELETE /auth/session and the 401
// Unauthorized answer).
func clearedSessionCookieHeader() string {
	return (&http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     BaseURL,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}).String()
}
