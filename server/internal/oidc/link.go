package oidc

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"area/server/internal/auth"
)

// The link of an identity to an existing account (ADR 0034): the same trip to
// the provider as a login, opened with the password of the account and ended
// with its session.

// MobileLinkReturnURL is where the mobile client receives the end of a link
// (contract, oidcCallback).
const MobileLinkReturnURL = "eu.area.mobile://identity/callback"

// webLinkReturnPath follows the origin of the web client in the return address
// of a link (contract, oidcCallback).
const webLinkReturnPath = "/identity/callback"

// Link is a link in progress. The session of UserID ends it, so it needs no
// binding secret.
type Link struct {
	UserID    uuid.UUID
	Client    Client
	Nonce     string
	Verifier  string
	ExpiresAt time.Time
}

// AuthorizeLink opens the link of an identity to account, and returns the
// address of the login page of the provider. It returns auth.ErrAccountLinked,
// auth.ErrInvalidCredentials when password is not the one of the account,
// ErrWebClientNotConfigured or ErrUnavailable.
func (s *Service) AuthorizeLink(ctx context.Context, account auth.Account, client Client, password string) (string, error) {
	if client == ClientWeb && s.webOrigin == "" {
		return "", ErrWebClientNotConfigured
	}
	if err := s.accounts.CheckIdentityLink(ctx, account, s.provider.Issuer(), password); err != nil {
		return "", err
	}
	secrets, err := drawSecrets(2)
	if err != nil {
		return "", err
	}
	state, nonce := secrets[0], secrets[1]
	verifier := oauth2.GenerateVerifier()
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	address, err := s.provider.AuthorizationURL(ctx, state, nonce, verifier)
	if err != nil {
		return "", err
	}
	stateHash, _ := hashSecret(state)
	err = s.store.SaveLink(ctx, stateHash, Link{
		UserID: account.ID, Client: client, Nonce: nonce, Verifier: verifier, ExpiresAt: s.now().Add(LoginTTL),
	})
	if err != nil {
		return "", fmt.Errorf("save the link: %w", err)
	}
	return address, nil
}

// CompleteLink ends the link of state, which account must have opened: the
// state is used once, then code is exchanged, the ID token checked, and the
// identity linked. It returns ErrInvalidState, ErrRejected, ErrUnavailable,
// auth.ErrIdentityTaken or auth.ErrAccountLinked.
func (s *Service) CompleteLink(ctx context.Context, account auth.Account, state, code string) error {
	stateHash, ok := hashSecret(state)
	if !ok {
		return ErrInvalidState
	}
	nonce, verifier, err := s.store.ConsumeLink(ctx, stateHash, account.ID, s.now())
	if err != nil {
		return err
	}
	identity, err := s.identify(ctx, code, verifier, nonce)
	if err != nil {
		return err
	}
	return s.accounts.LinkIdentity(ctx, account, identity)
}

// Linked reports whether account has an identity of the provider.
func (s *Service) Linked(ctx context.Context, account auth.Account) (bool, error) {
	return s.accounts.HasIdentity(ctx, account, s.provider.Issuer())
}
