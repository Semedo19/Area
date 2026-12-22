package oidctest

import (
	"context"
	"net/url"
	"sync"

	"area/server/internal/oidc"
)

// Issuer is the issuer of the fake Provider.
const Issuer = "https://issuer.example"

// LoginPage is the login page of the fake Provider.
const LoginPage = Issuer + "/authorize"

// Provider stands in for the OIDC provider (oidc.Identifier). It accepts the
// codes given to Accept, for their identity, once each, and only with the
// nonce and the verifier of the login that asked for the code. Err, when set,
// is returned by every call.
type Provider struct {
	mu sync.Mutex
	// Err fails every call.
	Err error
	// codes are the codes the fake accepts, with their identity.
	codes map[string]oidc.Claims
	// logins are the nonce and the verifier of each state sent to the login
	// page, by state.
	logins map[string][2]string
	// pending is the state of the last login page asked for, which the next
	// accepted code belongs to.
	pending string
	bound   map[string]string // code → state
}

var _ oidc.Identifier = (*Provider)(nil)

// NewProvider returns a fake provider that accepts no code yet.
func NewProvider() *Provider {
	return &Provider{codes: map[string]oidc.Claims{}, logins: map[string][2]string{}, bound: map[string]string{}}
}

func (*Provider) Issuer() string { return Issuer }

func (p *Provider) AuthorizationURL(_ context.Context, state, nonce, verifier string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Err != nil {
		return "", p.Err
	}
	p.logins[state] = [2]string{nonce, verifier}
	p.pending = state
	return LoginPage + "?" + url.Values{"state": {state}}.Encode(), nil
}

// Accept makes code the answer of the login page to the last login asked
// for, for the identity of claims, as when the user logs in at the provider.
// It returns the state of that login.
func (p *Provider) Accept(code string, claims oidc.Claims) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.codes[code] = claims
	p.bound[code] = p.pending
	return p.pending
}

func (p *Provider) Identify(_ context.Context, code, verifier, nonce string) (oidc.Claims, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Err != nil {
		return oidc.Claims{}, p.Err
	}
	claims, ok := p.codes[code]
	login := p.logins[p.bound[code]]
	if !ok || login != [2]string{nonce, verifier} {
		return oidc.Claims{}, oidc.ErrRejected
	}
	delete(p.codes, code)
	return claims, nil
}
