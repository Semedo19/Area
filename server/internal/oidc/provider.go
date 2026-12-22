package oidc

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"area/server/internal/config"
)

// scopes asks the provider for the identity and the address of the user,
// nothing else (ADR 0008).
var scopes = []string{gooidc.ScopeOpenID, "email", "profile"}

var (
	// ErrUnavailable: the provider could not be reached, or answered with an
	// error of its own (discovery, keys, token endpoint). Trying later may
	// work.
	ErrUnavailable = errors.New("identity provider unavailable")
	// ErrRejected: the provider refused the code, or its ID token failed a
	// check, or gave no address. Trying again with the same code will not
	// work.
	ErrRejected = errors.New("identity provider refused the login")
)

// Claims is what the login keeps of a verified ID token.
type Claims struct {
	Subject string
	Email   string
}

// Provider is the OIDC provider of the login (ADR 0029), reached through the
// outbound client of the server. Its discovery document is read at the first
// login, then kept: a provider down at start-up does not stop the API.
type Provider struct {
	cfg         config.OIDC
	redirectURL string
	client      *http.Client

	mu         sync.Mutex
	discovered *discovered
}

// discovered is what the discovery document gives: where to send the user,
// where to exchange the code, and how to check the ID token.
type discovered struct {
	oauth    oauth2.Config
	verifier *gooidc.IDTokenVerifier
}

// NewProvider returns the provider of cfg. The provider sends the browser
// back to redirectURL, and every call goes through client.
func NewProvider(cfg config.OIDC, redirectURL string, client *http.Client) *Provider {
	return &Provider{cfg: cfg, redirectURL: redirectURL, client: client}
}

// Issuer is the issuer of the configuration: with the subject of a token, it
// identifies a user.
func (p *Provider) Issuer() string { return p.cfg.Issuer }

// AuthorizationURL returns the address of the login page of the provider,
// with state, nonce and the S256 challenge of verifier.
func (p *Provider) AuthorizationURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	d, err := p.discover(ctx)
	if err != nil {
		return "", err
	}
	return d.oauth.AuthCodeURL(state, gooidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), nil
}

// Identify exchanges code with verifier, then checks the ID token: its
// signature by the keys of the provider, issuer, audience, expiry, nonce, and
// an address that the provider has verified. The tokens of the provider are dropped once read: none is kept (ADR 0029).
func (p *Provider) Identify(ctx context.Context, code, verifier, nonce string) (Claims, error) {
	d, err := p.discover(ctx)
	if err != nil {
		return Claims{}, err
	}
	token, err := d.oauth.Exchange(gooidc.ClientContext(ctx, p.client), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Claims{}, exchangeError(err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok || raw == "" {
		return Claims{}, fmt.Errorf("%w: no ID token in the answer of the token endpoint", ErrRejected)
	}
	failed := new(keysFailure)
	idToken, err := d.verifier.Verify(context.WithValue(ctx, keysFailureKey{}, failed), raw)
	if err != nil {
		if failed.err != nil {
			return Claims{}, fmt.Errorf("%w: fetch the keys of the provider: %w", ErrUnavailable, failed.err)
		}
		return Claims{}, fmt.Errorf("%w: verify the ID token: %w", ErrRejected, err)
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 {
		return Claims{}, fmt.Errorf("%w: the nonce of the ID token is not the one of the login", ErrRejected)
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}
	if err := idToken.Claims(&claims); err != nil || claims.Email == "" {
		return Claims{}, fmt.Errorf("%w: the ID token gives no address", ErrRejected)
	}
	// An address the provider has not verified may be another person's: its
	// account would take that address before them (ADR 0029).
	if !claims.EmailVerified {
		return Claims{}, fmt.Errorf("%w: the provider has not verified the address", ErrRejected)
	}
	return Claims{Subject: idToken.Subject, Email: claims.Email}, nil
}

// Probe reads the discovery document again, for the oidc check of /health
// (ADR 0026): it never uses the copy kept for the logins, which would hide an
// outage once read.
func (p *Provider) Probe(ctx context.Context) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.discoveryURL(), nil)
	if err != nil {
		return err
	}
	response, err := p.client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("discovery document: status %d", response.StatusCode)
	}
	var document struct {
		Issuer string `json:"issuer"`
	}
	if err := json.NewDecoder(response.Body).Decode(&document); err != nil {
		return fmt.Errorf("discovery document: %w", err)
	}
	if document.Issuer != p.cfg.Issuer {
		return fmt.Errorf("discovery document: issuer %q, want %q", document.Issuer, p.cfg.Issuer)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	return nil
}

// discover returns the discovery document, read once. A failure is not kept:
// the next login reads it again.
func (p *Provider) discover(ctx context.Context) (*discovered, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.discovered != nil {
		return p.discovered, nil
	}
	// go-oidc keeps the client of this context for the keys it fetches later,
	// not its deadline.
	provider, err := gooidc.NewProvider(gooidc.ClientContext(ctx, p.client), p.cfg.Issuer)
	if err != nil {
		return nil, fmt.Errorf("%w: read the discovery document: %w", ErrUnavailable, err)
	}
	var document struct {
		JWKSURL string `json:"jwks_uri"`
	}
	if err := provider.Claims(&document); err != nil || document.JWKSURL == "" {
		return nil, fmt.Errorf("%w: the discovery document gives no keys", ErrUnavailable)
	}
	remote := gooidc.NewRemoteKeySet(gooidc.ClientContext(context.Background(), p.client), document.JWKSURL)
	p.discovered = &discovered{
		oauth: oauth2.Config{
			ClientID:     p.cfg.ClientID,
			ClientSecret: p.cfg.ClientSecret.Reveal(),
			Endpoint:     provider.Endpoint(),
			RedirectURL:  p.redirectURL,
			Scopes:       scopes,
		},
		// No SupportedSigningAlgs: RS256 only, the algorithm every OIDC
		// provider must support (OIDC Core, section 15.1).
		verifier: gooidc.NewVerifier(p.cfg.Issuer, keySet{remote: remote}, &gooidc.Config{ClientID: p.cfg.ClientID}),
	}
	return p.discovered, nil
}

func (p *Provider) discoveryURL() string {
	return strings.TrimSuffix(p.cfg.Issuer, "/") + "/.well-known/openid-configuration"
}

// exchangeError sorts a failure of the token endpoint: a 4xx refuses the code,
// anything else (no answer, 429, 5xx) is the provider being unavailable.
func exchangeError(err error) error {
	var retrieve *oauth2.RetrieveError
	if errors.As(err, &retrieve) && retrieve.Response != nil {
		status := retrieve.Response.StatusCode
		if status >= http.StatusBadRequest && status < http.StatusInternalServerError && status != http.StatusTooManyRequests {
			// ErrorCode only: the description may quote the code.
			return fmt.Errorf("%w: token endpoint answered %d %s", ErrRejected, status, retrieve.ErrorCode)
		}
		return fmt.Errorf("%w: token endpoint answered %d", ErrUnavailable, status)
	}
	return fmt.Errorf("%w: exchange the code: %w", ErrUnavailable, err)
}

// keysFailure records, for one verification, that the keys of the provider
// could not be fetched. go-oidc turns that failure into the text of its error,
// which no longer tells it apart from a bad signature: keySet notes it here.
type keysFailure struct{ err error }

type keysFailureKey struct{}

// keySet is the remote key set of the provider, which notes a failure to
// fetch the keys in the keysFailure of the context.
type keySet struct{ remote *gooidc.RemoteKeySet }

func (k keySet) VerifySignature(ctx context.Context, jwt string) ([]byte, error) {
	payload, err := k.remote.VerifySignature(ctx, jwt)
	// The remote key set wraps an error only when it fetched no keys; a
	// signature that no key verifies, or a malformed token, is a plain one.
	if cause := errors.Unwrap(err); cause != nil {
		if failed, ok := ctx.Value(keysFailureKey{}).(*keysFailure); ok {
			failed.err = cause
		}
	}
	return payload, err
}
