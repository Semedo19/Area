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

// Store keeps accounts, confirmation links and sessions in memory. It is safe for concurrent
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
	confirmed    bool
	// confirmation is the link of an account to confirm.
	confirmation auth.Confirmation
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

func (s *Store) Register(_ context.Context, email, passwordHash string, confirmation auth.Confirmation) (auth.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(email)
	previous, exists := s.accounts[key]
	if exists && previous.confirmed {
		return auth.Account{}, auth.ErrEmailTaken
	}
	created := auth.Account{ID: uuid.New(), Email: email, CreatedAt: time.Now().UTC()}
	if exists {
		created.ID = previous.ID
	}
	s.accounts[key] = account{Account: created, passwordHash: passwordHash, confirmation: confirmation}
	return created, nil
}

func (s *Store) PasswordToConfirm(_ context.Context, tokenHash auth.TokenHash, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, ok := s.toConfirm(tokenHash, now)
	if !ok {
		return "", auth.ErrNotFound
	}
	return s.accounts[key].passwordHash, nil
}

func (s *Store) ConfirmAccount(_ context.Context, tokenHash auth.TokenHash, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, ok := s.toConfirm(tokenHash, now)
	if !ok {
		return auth.ErrNotFound
	}
	found := s.accounts[key]
	found.confirmed, found.confirmation = true, auth.Confirmation{}
	s.accounts[key] = found
	return nil
}

// toConfirm returns the key of the account that the link of tokenHash
// confirms at now. The caller holds the lock.
func (s *Store) toConfirm(tokenHash auth.TokenHash, now time.Time) (string, bool) {
	for key, found := range s.accounts {
		if !found.confirmed && found.confirmation.TokenHash == tokenHash && found.confirmation.ExpiresAt.After(now) {
			return key, true
		}
	}
	return "", false
}

func (s *Store) ReplaceConfirmation(_ context.Context, email string, confirmation auth.Confirmation) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(email)
	found, ok := s.accounts[key]
	if !ok || found.confirmed {
		return "", auth.ErrNotFound
	}
	found.confirmation = confirmation
	s.accounts[key] = found
	return found.Email, nil
}

func (s *Store) Credentials(_ context.Context, email string) (auth.Credentials, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, ok := s.accounts[strings.ToLower(email)]
	if !ok {
		return auth.Credentials{}, auth.ErrNotFound
	}
	return auth.Credentials{Account: found.Account, PasswordHash: found.passwordHash, Confirmed: found.confirmed}, nil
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
	previous, exists := s.accounts[key]
	if exists && previous.confirmed {
		return auth.Account{}, auth.ErrEmailTaken
	}
	created := auth.Account{ID: uuid.New(), Email: identity.Email, CreatedAt: time.Now().UTC()}
	if exists {
		created.ID = previous.ID
	}
	s.accounts[key] = account{Account: created, confirmed: true}
	s.identities[identityID] = key
	return created, nil
}

func (s *Store) HasIdentity(_ context.Context, userID uuid.UUID, issuer string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hasIdentity(userID, issuer), nil
}

// hasIdentity is HasIdentity for a caller that holds the lock.
func (s *Store) hasIdentity(userID uuid.UUID, issuer string) bool {
	for identity, key := range s.identities {
		if identity.issuer == issuer && s.accounts[key].ID == userID {
			return true
		}
	}
	return false
}

func (s *Store) LinkIdentity(_ context.Context, userID uuid.UUID, identity auth.Identity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	identityID := identityKey{identity.Issuer, identity.Subject}
	if _, taken := s.identities[identityID]; taken {
		return auth.ErrIdentityTaken
	}
	if s.hasIdentity(userID, identity.Issuer) {
		return auth.ErrAccountLinked
	}
	for key, found := range s.accounts {
		if found.ID == userID {
			s.identities[identityID] = key
			return nil
		}
	}
	return auth.ErrNotFound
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
