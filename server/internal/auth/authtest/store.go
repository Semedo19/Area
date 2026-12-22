// Package authtest provides an in-memory auth.Store, so that the tests of
// the accounts and of the API run without PostgreSQL. The behaviour of the
// real store is tested against a database in package auth.
package authtest

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"area/server/internal/auth"
)

// Store keeps accounts and sessions in memory. It is safe for concurrent
// use. Its zero value is not ready: use NewStore.
type Store struct {
	mu       sync.Mutex
	accounts map[string]account // by lower-case address, like the unique index
	sessions map[auth.TokenHash]auth.Session
	// identities maps an external identity to the lower-case address of its
	// account.
	identities map[identityKey]string
}

type identityKey struct{ issuer, subject string }

type account struct {
	auth.Account
	passwordHash string
}

var _ auth.Store = (*Store)(nil)

// NewStore returns an empty Store.
func NewStore() *Store {
	return &Store{
		accounts:   map[string]account{},
		sessions:   map[auth.TokenHash]auth.Session{},
		identities: map[identityKey]string{},
	}
}

func (s *Store) CreateAccount(_ context.Context, email, passwordHash string) (auth.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(email)
	if _, taken := s.accounts[key]; taken {
		return auth.Account{}, auth.ErrEmailTaken
	}
	created := auth.Account{ID: uuid.New(), Email: email, CreatedAt: time.Now().UTC()}
	s.accounts[key] = account{Account: created, passwordHash: passwordHash}
	return created, nil
}

func (s *Store) Credentials(_ context.Context, email string) (auth.Account, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, ok := s.accounts[strings.ToLower(email)]
	if !ok {
		return auth.Account{}, "", auth.ErrNotFound
	}
	return found.Account, found.passwordHash, nil
}

func (s *Store) AccountByIdentity(_ context.Context, issuer, subject string) (auth.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, ok := s.identities[identityKey{issuer, subject}]
	if !ok {
		return auth.Account{}, auth.ErrNotFound
	}
	return s.accounts[key].Account, nil
}

func (s *Store) CreateAccountWithIdentity(_ context.Context, identity auth.Identity) (auth.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	identityID := identityKey{identity.Issuer, identity.Subject}
	if _, taken := s.identities[identityID]; taken {
		return auth.Account{}, auth.ErrIdentityTaken
	}
	key := strings.ToLower(identity.Email)
	if _, taken := s.accounts[key]; taken {
		return auth.Account{}, auth.ErrEmailTaken
	}
	created := auth.Account{ID: uuid.New(), Email: identity.Email, CreatedAt: time.Now().UTC()}
	s.accounts[key] = account{Account: created}
	s.identities[identityID] = key
	return created, nil
}

func (s *Store) CreateSession(_ context.Context, session auth.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[session.TokenHash] = session
	return nil
}

func (s *Store) Session(_ context.Context, tokenHash auth.TokenHash) (auth.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[tokenHash]
	if !ok {
		return auth.Session{}, auth.ErrNotFound
	}
	return session, nil
}

func (s *Store) TouchSession(_ context.Context, tokenHash auth.TokenHash, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if session, ok := s.sessions[tokenHash]; ok {
		session.LastSeenAt = at
		s.sessions[tokenHash] = session
	}
	return nil
}

func (s *Store) DeleteSession(_ context.Context, tokenHash auth.TokenHash) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, tokenHash)
	return nil
}

// SessionCount returns the number of sessions kept, expired ones included.
func (s *Store) SessionCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sessions)
}
