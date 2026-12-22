// Package oidctest provides an in-memory oidc.Store and a fake provider, for
// the tests of the packages that use the OIDC login. The real store is tested
// against a database, and the real provider against a fake one over HTTP, in
// package oidc.
package oidctest

import (
	"context"
	"sync"
	"time"

	"area/server/internal/oidc"
)

// Store keeps the logins in progress in memory, with the rules of the queries
// of oidc.PostgresStore.
type Store struct {
	mu     sync.Mutex
	logins map[oidc.Hash]oidc.Login
}

var _ oidc.Store = (*Store)(nil)

// NewStore returns an empty Store.
func NewStore() *Store {
	return &Store{logins: map[oidc.Hash]oidc.Login{}}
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

func (s *Store) LoginClient(_ context.Context, state oidc.Hash, now time.Time) (oidc.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	login, ok := s.logins[state]
	if !ok || !login.ExpiresAt.After(now) {
		return "", oidc.ErrInvalidState
	}
	return login.Client, nil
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
