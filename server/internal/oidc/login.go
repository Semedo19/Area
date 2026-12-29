// Package oidc runs, in the API, the OIDC login (ADR 0008, ADR 0029): the
// state given to the login page of the provider, bound to the client that
// opened the flow by a secret only that client holds; the callback that sends
// the browser back to that client; and the end of the login, where the code
// is exchanged, the ID token checked, and a session opened on the account of
// the identity.
package oidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"area/server/internal/auth"
)

// Client is the client that opened a login, and that the browser goes back to
// (contract, AuthorizeInput).
type Client string

// The clients of AREA.
const (
	ClientWeb    Client = "web"
	ClientMobile Client = "mobile"
)

// MobileReturnURL is where the mobile client receives the end of a login
// (contract, oidcCallback).
const MobileReturnURL = "eu.area.mobile://auth/callback"

// webReturnPath follows the origin of the web client in its return address
// (contract, oidcCallback).
const webReturnPath = "/login/callback"

// CallbackPath is the callback of the login under the public address of the
// API, the address to declare at the provider (contract, oidcCallback).
const CallbackPath = "/api/auth/oidc/callback"

// LoginTTL is how long a login may take, from its start to its end: past it,
// the state is refused and the user starts again (ADR 0029).
const LoginTTL = 10 * time.Minute

// providerTimeout bounds each step that calls the provider, under the write
// timeout of the API (httpserver.WriteTimeout), which would drop a later
// answer.
const providerTimeout = 10 * time.Second

// secretBytes is the size of a state, a nonce and a binding secret: 32 random
// bytes, 43 characters of unpadded base64url.
const secretBytes = 32

// standardErrors are the OAuth2 error codes that the callback passes on to
// the client (RFC 6749, section 4.1.2.1). Any other becomes server_error.
var standardErrors = []string{
	"access_denied", "invalid_request", "unauthorized_client", "unsupported_response_type",
	"invalid_scope", "server_error", "temporarily_unavailable",
}

var (
	// ErrInvalidState: the state is unknown, expired or already used, was
	// opened for the other client, or comes without its binding secret. A
	// refused state is not used.
	ErrInvalidState = errors.New("invalid oidc state")
	// ErrWebClientNotConfigured: the web client has no origin on this server
	// (WEB_ORIGIN), so a login cannot send the browser back to it.
	ErrWebClientNotConfigured = errors.New("web client not configured")
)

// Hash is the SHA-256 of a state or of a binding secret, the only form the
// database keeps.
type Hash [sha256.Size]byte

// Login is a login in progress.
type Login struct {
	Binding   Hash
	Client    Client
	Nonce     string
	Verifier  string
	ExpiresAt time.Time
}

// Flow is what the callback of the provider needs to know of a state.
type Flow struct {
	// Client is the client to send the browser back to.
	Client Client
	// Link tells the link of an identity (ADR 0034) from a login.
	Link bool
}

// Store keeps the logins and the links in progress. It applies no rule but the
// ones its queries hold.
type Store interface {
	// SaveLogin records the login of state, and deletes the expired ones.
	SaveLogin(ctx context.Context, state Hash, login Login) error
	// Flow returns the login or the link of state, if it has not expired at
	// now, or ErrInvalidState. It does not use the state.
	Flow(ctx context.Context, state Hash, now time.Time) (Flow, error)
	// ConsumeLogin deletes the login of state if it was opened by client with
	// binding and has not expired at now, and returns its nonce and PKCE
	// verifier. Otherwise it changes nothing and returns ErrInvalidState.
	ConsumeLogin(ctx context.Context, state, binding Hash, client Client, now time.Time) (nonce, verifier string, err error)
	// SaveLink records the link of state, and deletes the expired ones of its
	// user.
	SaveLink(ctx context.Context, state Hash, link Link) error
	// ConsumeLink deletes the link of state if userID opened it and it has not
	// expired at now, and returns its nonce and PKCE verifier. Otherwise it
	// changes nothing and returns ErrInvalidState.
	ConsumeLink(ctx context.Context, state Hash, userID uuid.UUID, now time.Time) (nonce, verifier string, err error)
}

// Identifier talks to the provider (Provider).
type Identifier interface {
	Issuer() string
	AuthorizationURL(ctx context.Context, state, nonce, verifier string) (string, error)
	Identify(ctx context.Context, code, verifier, nonce string) (Claims, error)
}

// Accounts opens the session of an identity, and links one to an account
// (auth.Service). Its errors are those of package auth.
type Accounts interface {
	HasIdentity(ctx context.Context, account auth.Account, issuer string) (bool, error)
	CheckIdentityLink(ctx context.Context, account auth.Account, issuer, password string) error
	LinkIdentity(ctx context.Context, account auth.Account, identity auth.Identity) error
	IdentityLogin(ctx context.Context, identity auth.Identity, previous string) (string, error)
}

// Service runs the OIDC login, and the link of an identity (link.go).
type Service struct {
	store    Store
	provider Identifier
	accounts Accounts
	// webOrigin starts the return addresses of the web client. Empty, the
	// server knows none.
	webOrigin string
	now       func() time.Time
}

// NewService returns the OIDC login. webOrigin is the origin of the web
// client (WEB_ORIGIN), or empty.
func NewService(store Store, provider Identifier, accounts Accounts, webOrigin string) *Service {
	return &Service{store: store, provider: provider, accounts: accounts, webOrigin: webOrigin, now: time.Now}
}

// Authorize opens a login for client, and returns the address of the login
// page of the provider and the binding secret, which only client must hold
// until it ends the login.
func (s *Service) Authorize(ctx context.Context, client Client) (address, binding string, err error) {
	if client == ClientWeb && s.webOrigin == "" {
		return "", "", ErrWebClientNotConfigured
	}
	secrets, err := drawSecrets(3)
	if err != nil {
		return "", "", err
	}
	state, nonce, binding := secrets[0], secrets[1], secrets[2]
	verifier := oauth2.GenerateVerifier()
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	// The provider is reached before the login is recorded: a provider down
	// leaves nothing behind.
	address, err = s.provider.AuthorizationURL(ctx, state, nonce, verifier)
	if err != nil {
		return "", "", err
	}
	stateHash, _ := hashSecret(state)
	bindingHash, _ := hashSecret(binding)
	err = s.store.SaveLogin(ctx, stateHash, Login{
		Binding: bindingHash, Client: client, Nonce: nonce, Verifier: verifier, ExpiresAt: s.now().Add(LoginTTL),
	})
	if err != nil {
		return "", "", fmt.Errorf("save the login: %w", err)
	}
	return address, binding, nil
}

// Callback returns where to send the browser back after the login page of the
// provider: the address of the client of state, for a login or for a link, with
// the outcome in its fragment. It uses nothing and calls nobody (ADR 0029). An
// unknown or expired state gives ErrInvalidState: no client is known to go back
// to.
func (s *Service) Callback(ctx context.Context, state, code, oauthError string) (string, error) {
	hash, ok := hashSecret(state)
	if !ok {
		return "", ErrInvalidState
	}
	flow, err := s.store.Flow(ctx, hash, s.now())
	if err != nil {
		return "", err
	}
	if flow.Client == ClientWeb && s.webOrigin == "" {
		// The web origin was removed after the flow was opened.
		return "", ErrInvalidState
	}
	fragment := url.Values{}
	if code == "" || oauthError != "" {
		fragment.Set("error", standardError(oauthError))
	} else {
		fragment.Set("state", state)
		fragment.Set("code", code)
	}
	return s.returnURL(flow) + "#" + fragment.Encode(), nil
}

// returnURL is the address of the client that flow goes back to.
func (s *Service) returnURL(flow Flow) string {
	switch {
	case flow.Client == ClientWeb && flow.Link:
		return s.webOrigin + webLinkReturnPath
	case flow.Client == ClientWeb:
		return s.webOrigin + webReturnPath
	case flow.Link:
		return MobileLinkReturnURL
	default:
		return MobileReturnURL
	}
}

// Complete ends the login of state for client, which proves it opened it with
// binding: the state is used once, then code is exchanged, the ID token
// checked, and a session opened on the account of the identity. previous is
// the token of the session that the new one replaces, or empty. It returns
// the token of the new session, or ErrInvalidState, ErrRejected,
// ErrUnavailable, auth.ErrEmailTaken.
func (s *Service) Complete(ctx context.Context, client Client, state, code, binding, previous string) (string, error) {
	stateHash, okState := hashSecret(state)
	bindingHash, okBinding := hashSecret(binding)
	if !okState || !okBinding {
		return "", ErrInvalidState
	}
	nonce, verifier, err := s.store.ConsumeLogin(ctx, stateHash, bindingHash, client, s.now())
	if err != nil {
		return "", err
	}
	identity, err := s.identify(ctx, code, verifier, nonce)
	if err != nil {
		return "", err
	}
	token, err := s.accounts.IdentityLogin(ctx, identity, previous)
	if errors.Is(err, auth.ErrInvalidIdentity) {
		return "", fmt.Errorf("%w: %w", ErrRejected, err)
	}
	return token, err
}

// identify exchanges code for the identity that the provider proves.
func (s *Service) identify(ctx context.Context, code, verifier, nonce string) (auth.Identity, error) {
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	claims, err := s.provider.Identify(ctx, code, verifier, nonce)
	if err != nil {
		return auth.Identity{}, err
	}
	return auth.Identity{Issuer: s.provider.Issuer(), Subject: claims.Subject, Email: claims.Email}, nil
}

// drawSecrets draws n random secrets of secretBytes, in unpadded base64url.
func drawSecrets(n int) ([]string, error) {
	secrets := make([]string, n)
	for i := range secrets {
		raw := make([]byte, secretBytes)
		if _, err := rand.Read(raw); err != nil {
			return nil, fmt.Errorf("draw a secret: %w", err)
		}
		secrets[i] = base64.RawURLEncoding.EncodeToString(raw)
	}
	return secrets, nil
}

// hashSecret returns the hash of a state or a binding secret sent back by a
// client, and false when it cannot be one of ours: no lookup is then needed.
func hashSecret(secret string) (Hash, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(secret)
	if err != nil || len(raw) != secretBytes {
		return Hash{}, false
	}
	return sha256.Sum256(raw), true
}

// standardError keeps a standard OAuth2 error code, and turns any other, or
// none, into server_error.
func standardError(code string) string {
	if slices.Contains(standardErrors, code) {
		return code
	}
	return "server_error"
}
