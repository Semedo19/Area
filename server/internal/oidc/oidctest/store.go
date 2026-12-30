// Package oidctest provides an in-memory oidc.Store and a fake provider, for
// the tests of the packages that use the OIDC login. The real store is tested
// against a database, and the real provider against a fake one over HTTP, in
// package oidc.
package oidctest

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"area/server/internal/oidc"
)

// Store keeps the logins and the links in progress in memory, with the rules of the queries
// of oidc.PostgresStore.
type Store struct {
	mu     sync.Mutex
	logins map[oidc.Hash]oidc.Login
	links  map[oidc.Hash]oidc.Link
}

var _ oidc.Store = (*Store)(nil)

// NewStore returns an empty Store.
func NewStore() *Store {
	return &Store{logins: map[oidc.Hash]oidc.Login{}, links: map[oidc.Hash]oidc.Link{}}
}

func (s *Store) SaveLogin(_ context.Context, state oidc.Hash, login oidc.Login) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for hash, kept := range s.logins {
		if !kept.ExpiresAt.After(now) {
			delete(s.logins, hash)
		}
	}
	s.logins[state] = login
	return nil
}

func (s *Store) Flow(_ context.Context, state oidc.Hash, now time.Time) (oidc.Flow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if login, ok := s.logins[state]; ok && login.ExpiresAt.After(now) {
		return oidc.Flow{Client: login.Client}, nil
	}
	if link, ok := s.links[state]; ok && link.ExpiresAt.After(now) {
		return oidc.Flow{Client: link.Client, Link: true}, nil
	}
	return oidc.Flow{}, oidc.ErrInvalidState
}

func (s *Store) SaveLink(_ context.Context, state oidc.Hash, link oidc.Link) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.links[state] = link
	return nil
}

func (s *Store) ConsumeLink(_ context.Context, state oidc.Hash, userID uuid.UUID, now time.Time) (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	link, ok := s.links[state]
	if !ok || link.UserID != userID || !link.ExpiresAt.After(now) {
		return "", "", oidc.ErrInvalidState
	}
	delete(s.links, state)
	return link.Nonce, link.Verifier, nil
}

func (s *Store) ConsumeLogin(_ context.Context, state, binding oidc.Hash, client oidc.Client, now time.Time) (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	login, ok := s.logins[state]
	if !ok || login.Binding != binding || login.Client != client || !login.ExpiresAt.After(now) {
		return "", "", oidc.ErrInvalidState
	}
	delete(s.logins, state)
	return login.Nonce, login.Verifier, nil
}

// Len returns the number of logins kept, expired ones included.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.logins)
}
