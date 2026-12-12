// Package subscriptions runs, in the API, the link flow of a service
// (ADR 0016): the state given to the consent page, the callback that sends
// the browser back to its client, and the end of the link, under the session
// of the user. The connectors build the consent address, exchange the code
// and keep the tokens (ADR 0005, ADR 0022).
package subscriptions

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
)

// Client is the client that the browser goes back to after the consent page
// (contract, AuthorizeInput).
type Client string

// The clients of AREA.
const (
	ClientWeb    Client = "web"
	ClientMobile Client = "mobile"
)

// MobileReturnURL is where the mobile client receives the end of a link
// (contract, subscriptionCallback).
const MobileReturnURL = "eu.area.mobile://subscriptions/callback"

// webReturnPath follows the origin of the web client in its return address
// (contract, subscriptionCallback).
const webReturnPath = "/subscriptions/callback"

// StateTTL is how long a link flow may take, from the consent page to its
// end: past it, the state is refused and the user links the service again.
const StateTTL = 10 * time.Minute

// secretBytes is the size of a state and of a PKCE verifier: 32 random
// bytes, 43 characters of unpadded base64url.
const secretBytes = 32

// standardErrors are the OAuth2 error codes that the callback passes on to
// the client (RFC 6749, section 4.1.2.1). Any other becomes server_error.
var standardErrors = []string{
	"access_denied", "invalid_request", "unauthorized_client", "unsupported_response_type",
	"invalid_scope", "server_error", "temporarily_unavailable",
}

var (
	// ErrInvalidState: the state is unknown, expired, already used, or opened
	// by another user or for another service.
	ErrInvalidState = errors.New("invalid oauth state")
	// ErrWebClientNotConfigured: the web client has no origin on this server
	// (WEB_ORIGIN), so a link cannot send the browser back to it.
	ErrWebClientNotConfigured = errors.New("web client not configured")
)

// Subscription is the link of a user to a service, without any token.
type Subscription struct {
	Service string
	// State is active or needs_reconnect (ADR 0008).
	State string
}

// StateHash is the SHA-256 of a state, the only form the database keeps.
type StateHash [sha256.Size]byte

// State is a link flow in progress.
type State struct {
	UserID    uuid.UUID
	Service   string
	Client    Client
	Verifier  string
	ExpiresAt time.Time
}

// Store keeps the states of the link flows in progress, and reads the
// subscriptions of a user. It applies no rule but the ones its queries hold.
type Store interface {
	// SaveState records a state, and deletes the expired states of its user.
	SaveState(ctx context.Context, hash StateHash, state State) error
	// StateClient returns the client of a state of service that has not
	// expired at now, or ErrInvalidState. It does not use the state.
	StateClient(ctx context.Context, hash StateHash, service string, now time.Time) (Client, error)
	// ConsumeState deletes the state of userID and service that has not
	// expired at now, and returns its PKCE verifier, or ErrInvalidState.
	ConsumeState(ctx context.Context, hash StateHash, userID uuid.UUID, service string, now time.Time) (string, error)
	// List returns the subscriptions of userID, by service.
	List(ctx context.Context, userID uuid.UUID) ([]Subscription, error)
}

// Linker asks the connectors to build the consent address, and to exchange
// the code (connectorsclient.Client). Its errors are those of
// connectorsclient.
type Linker interface {
	AuthorizationURL(ctx context.Context, service, state, challenge, redirectURI string) (string, error)
	Link(ctx context.Context, service string, userID uuid.UUID, code, verifier, redirectURI string) (string, error)
}

// Service runs the link flow.
type Service struct {
	store  Store
	linker Linker
	// publicURL is the address of the API as browsers and services reach it,
	// such as http://localhost:8080.
	publicURL string
	// webReturnURL is the return address of the web client, empty when the
	// server knows no web origin.
	webReturnURL string
	now          func() time.Time
}

// NewService returns the link flow of the API at publicURL. webOrigin is the
// origin of the web client (WEB_ORIGIN), or empty.
func NewService(store Store, linker Linker, publicURL, webOrigin string) *Service {
	webReturnURL := ""
	if webOrigin != "" {
		webReturnURL = webOrigin + webReturnPath
	}
	return &Service{store: store, linker: linker, publicURL: publicURL, webReturnURL: webReturnURL, now: time.Now}
}

// Authorize opens a link flow of userID to service, and returns the address
// of the consent page. The browser comes back to client.
func (s *Service) Authorize(ctx context.Context, userID uuid.UUID, service string, client Client) (string, error) {
	if client == ClientWeb && s.webReturnURL == "" {
		return "", ErrWebClientNotConfigured
	}
	state, hash, err := newState()
	if err != nil {
		return "", err
	}
	verifier, err := randomString()
	if err != nil {
		return "", fmt.Errorf("draw a PKCE verifier: %w", err)
	}
	// The connectors know the service: an unknown one is refused before a
	// state is recorded.
	address, err := s.linker.AuthorizationURL(ctx, service, state, challengeOf(verifier), s.redirectURI(service))
	if err != nil {
		return "", err
	}
	err = s.store.SaveState(ctx, hash, State{
		UserID: userID, Service: service, Client: client, Verifier: verifier, ExpiresAt: s.now().Add(StateTTL),
	})
	if err != nil {
		return "", fmt.Errorf("save the state: %w", err)
	}
	return address, nil
}

// Callback returns where to send the browser back after the consent page of
// service: the address of the client of state, with the outcome in its
// fragment. It links nothing (ADR 0016). An unknown or expired state gives
// ErrInvalidState: no client is known to go back to.
func (s *Service) Callback(ctx context.Context, service, state, code, oauthError string) (string, error) {
	hash, ok := hashState(state)
	if !ok {
		return "", ErrInvalidState
	}
	client, err := s.store.StateClient(ctx, hash, service, s.now())
	if err != nil {
		return "", err
	}
	base := MobileReturnURL
	if client == ClientWeb {
		base = s.webReturnURL
	}
	if base == "" {
		// The web origin was removed after the flow was opened.
		return "", ErrInvalidState
	}
	fragment := url.Values{"service": {service}}
	if code == "" || oauthError != "" {
		fragment.Set("error", standardError(oauthError))
	} else {
		fragment.Set("state", state)
		fragment.Set("code", code)
	}
	return base + "#" + fragment.Encode(), nil
}

// Complete ends the link flow of state under the session of userID: the
// state is used once, then the connectors exchange code (ADR 0016). It
// returns the state of the Subscription.
func (s *Service) Complete(ctx context.Context, userID uuid.UUID, service, state, code string) (string, error) {
	hash, ok := hashState(state)
	if !ok {
		return "", ErrInvalidState
	}
	verifier, err := s.store.ConsumeState(ctx, hash, userID, service, s.now())
	if err != nil {
		return "", err
	}
	return s.linker.Link(ctx, service, userID, code, verifier, s.redirectURI(service))
}

// List returns the subscriptions of userID.
func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]Subscription, error) {
	return s.store.List(ctx, userID)
}

// redirectURI is the callback of service, the address to declare at the
// service (contract, subscriptionCallback).
func (s *Service) redirectURI(service string) string {
	return s.publicURL + "/api/subscriptions/" + url.PathEscape(service) + "/callback"
}

// newState draws a state: the client gets it, the database its hash.
func newState() (string, StateHash, error) {
	state, err := randomString()
	if err != nil {
		return "", StateHash{}, fmt.Errorf("draw a state: %w", err)
	}
	hash, _ := hashState(state)
	return state, hash, nil
}

// hashState returns the hash of a state sent back by a client, and false when
// it cannot be one of ours: no lookup is then needed.
func hashState(state string) (StateHash, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(state)
	if err != nil || len(raw) != secretBytes {
		return StateHash{}, false
	}
	return sha256.Sum256(raw), true
}

// randomString draws secretBytes random bytes, in unpadded base64url.
func randomString() (string, error) {
	raw := make([]byte, secretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// challengeOf is the S256 challenge of a PKCE verifier (RFC 7636, section
// 4.2).
func challengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// standardError keeps a standard OAuth2 error code, and turns any other, or
// none, into server_error.
func standardError(code string) string {
	if slices.Contains(standardErrors, code) {
		return code
	}
	return "server_error"
}
