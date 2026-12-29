package api

import (
	"context"
	"crypto/sha256"
	"mime"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"area/server/internal/generated/publicapi"
	"area/server/internal/ratelimit"
)

// Limits of the attempts (ADR 0032). The limit of an e-mail stays above twice
// the one of an address, the most that an address can send within a window of
// the e-mail: a single address, or a single IPv6 /64, can never lock someone
// else out. A client that holds several of them can, such as an IPv6
// subscriber with a /56: the ADR accepts it.
const (
	loginWindow = 15 * time.Minute
	// loginsPerAddress counts every login, successful or not: each one costs
	// a password hash (ADR 0020).
	loginsPerAddress = 30
	// loginFailuresPerEmail stops an attack on one account from many
	// addresses.
	loginFailuresPerEmail = 100

	mailWindow = time.Hour
	// mailsPerAddress counts the registrations and the new confirmation
	// links, whatever their answer.
	mailsPerAddress = 10
	// mailsPerEmail bounds the e-mails sent to one address.
	mailsPerEmail = 30

	oidcWindow = 15 * time.Minute
	// oidcCallsPerAddress: a login takes two calls.
	oidcCallsPerAddress = 60
)

// emailKey identifies an e-mail in the counters by its SHA-256: a fixed size,
// whatever the client sends, and no address kept in clear.
type emailKey [sha256.Size]byte

// keyOf ignores the case of email, as the accounts do.
func keyOf(email string) emailKey {
	return sha256.Sum256([]byte(strings.ToLower(email)))
}

// attemptLimits counts the attempts on the public operations of the accounts,
// and on the link of an identity, which tries a password and calls the provider
// (ADR 0034).
type attemptLimits struct {
	// trustedProxies are the only peers whose X-Forwarded-For is read.
	trustedProxies []netip.Prefix

	loginsByAddress *ratelimit.Limiter[netip.Prefix]
	loginsByEmail   *ratelimit.Limiter[emailKey]
	mailsByAddress  *ratelimit.Limiter[netip.Prefix]
	mailsByEmail    *ratelimit.Limiter[emailKey]
	oidcByAddress   *ratelimit.Limiter[netip.Prefix]
}

func newAttemptLimits(trustedProxies []netip.Prefix) *attemptLimits {
	return &attemptLimits{
		trustedProxies:  trustedProxies,
		loginsByAddress: ratelimit.New[netip.Prefix](loginsPerAddress, loginWindow),
		loginsByEmail:   ratelimit.New[emailKey](loginFailuresPerEmail, loginWindow),
		mailsByAddress:  ratelimit.New[netip.Prefix](mailsPerAddress, mailWindow),
		mailsByEmail:    ratelimit.New[emailKey](mailsPerEmail, mailWindow),
		oidcByAddress:   ratelimit.New[netip.Prefix](oidcCallsPerAddress, oidcWindow),
	}
}

// byAddress returns the limiter of the client addresses for an operation, or
// nil when it is not limited. ConfirmAccount is not, since the contract does
// not declare 429 for it: the holder of a valid link can make the API hash
// passwords without limit (ADR 0032).
func (l *attemptLimits) byAddress(operationID string) *ratelimit.Limiter[netip.Prefix] {
	switch operationID {
	case "CreateSession", "CreateToken", "AuthorizeIdentityLink":
		return l.loginsByAddress
	case "Register", "ResendConfirmation":
		return l.mailsByAddress
	case "AuthorizeOidc", "CompleteOidcSession", "CompleteOidcToken", "CompleteIdentityLink":
		return l.oidcByAddress
	default:
		return nil
	}
}

// byEmail returns the limiter of the e-mail that request targets, with its
// key, or nil when it targets none. The link of an identity targets the one of
// its session, which ctx holds.
func (l *attemptLimits) byEmail(ctx context.Context, request any) (*ratelimit.Limiter[emailKey], emailKey) {
	switch r := request.(type) {
	case publicapi.CreateSessionRequestObject:
		return l.loginsByEmail, keyOf(r.Body.Email)
	case publicapi.CreateTokenRequestObject:
		return l.loginsByEmail, keyOf(r.Body.Email)
	case publicapi.AuthorizeIdentityLinkRequestObject:
		session, err := sessionFrom(ctx)
		if err != nil {
			// A bug, which the handler reports.
			return nil, emailKey{}
		}
		return l.loginsByEmail, keyOf(session.Account.Email)
	case publicapi.RegisterRequestObject:
		return l.mailsByEmail, keyOf(r.Body.Email)
	case publicapi.ResendConfirmationRequestObject:
		return l.mailsByEmail, keyOf(r.Body.Email)
	default:
		return nil, emailKey{}
	}
}

// countsAgainstEmail reports whether an answer spends the budget of the
// targeted e-mail: a wrong password, or a link that may have been sent. The
// answer to ResendConfirmation is always the same, and always counts: the
// limit does not tell whether the address has an account.
func countsAgainstEmail(response any) bool {
	switch response.(type) {
	case publicapi.CreateSession401JSONResponse, publicapi.CreateToken401JSONResponse,
		publicapi.AuthorizeIdentityLink401JSONResponse,
		publicapi.Register201Response, publicapi.ResendConfirmation204Response:
		return true
	default:
		return false
	}
}

// limitAttempts is the strict middleware that answers 429 too_many_requests
// past the limits of the client address or of the targeted e-mail.
func (s *Server) limitAttempts(next publicapi.StrictHandlerFunc, operationID string) publicapi.StrictHandlerFunc {
	byAddress := s.limits.byAddress(operationID)
	if byAddress == nil {
		return next
	}
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		if !sendsJSON(r) {
			writeAPIError(w, http.StatusBadRequest, publicapi.ApiErrorCodeInvalidRequest, "the Content-Type must be application/json")
			return nil, nil
		}
		if !byAddress.Allow(clientNetwork(r, s.limits.trustedProxies)) {
			writeTooManyRequests(w)
			return nil, nil
		}
		byEmail, email := s.limits.byEmail(ctx, request)
		if byEmail == nil {
			return next(ctx, w, r, request)
		}
		if !byEmail.Allow(email) {
			writeTooManyRequests(w)
			return nil, nil
		}
		response, err := next(ctx, w, r, request)
		if !countsAgainstEmail(response) {
			byEmail.Refund(email)
		}
		return response, err
	}
}

// sendsJSON reports whether the body of r is declared as JSON, the only type of
// the contract. A page of another site can make the browser of a visitor send
// the other types without asking the API, and would so spend the limits of
// that visitor. JSON needs a preflight, which the API never grants.
func sendsJSON(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == "application/json"
}

// writeTooManyRequests does not tell which limit was reached.
func writeTooManyRequests(w http.ResponseWriter) {
	writeAPIError(w, http.StatusTooManyRequests, publicapi.ApiErrorCodeTooManyRequests, "too many attempts, try again later")
}
