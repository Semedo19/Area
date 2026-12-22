// Package auth holds the local accounts and the sessions of the clients
// (ADR 0008): registration, login with a password hashed by Argon2id
// (ADR 0020), and opaque session tokens of which only the SHA-256 is stored.
//
// Service holds the rules; Store keeps the data, in PostgreSQL through
// PostgresStore. The API turns the errors of this package into the codes of
// the contract.
package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Errors returned by Service and Store.
var (
	// ErrEmailTaken: an account already has this address, whatever its case.
	ErrEmailTaken = errors.New("email already registered")
	// ErrInvalidCredentials: unknown address or wrong password. The two are
	// never told apart.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrUnauthenticated: session token unknown, malformed, expired or
	// deleted.
	ErrUnauthenticated = errors.New("unauthenticated")
	// ErrNotFound: a Store found no such account or session.
	ErrNotFound = errors.New("not found")
	// ErrIdentityTaken: an account already has this external identity. Two
	// first logins of one identity at once: the second one finds the
	// account of the first.
	ErrIdentityTaken = errors.New("identity already linked")
	// ErrInvalidIdentity: the provider gave an identity that cannot make an
	// account, such as an address that registration would refuse.
	ErrInvalidIdentity = errors.New("invalid external identity")
)

// Account is a user of AREA.
type Account struct {
	ID        uuid.UUID
	Email     string
	CreatedAt time.Time
}

// Identity is an external identity, proved by an OIDC provider (ADR 0008):
// the pair (Issuer, Subject) finds its account, never Email.
type Identity struct {
	// Issuer is the issuer of the configuration, not the claim of the token.
	Issuer  string
	Subject string
	// Email is the address the provider gave, used only to create the account.
	Email string
}

// Session is an open session of a client, found by the hash of its token.
type Session struct {
	TokenHash  TokenHash
	Account    Account
	CreatedAt  time.Time
	LastSeenAt time.Time
}

// Store keeps the accounts and the sessions. It applies no rule: Service
// decides, for example, when a session has expired.
type Store interface {
	// CreateAccount adds an account and returns it, or ErrEmailTaken.
	// passwordHash is in the format of HashPassword.
	CreateAccount(ctx context.Context, email, passwordHash string) (Account, error)
	// Credentials returns the account of email, whatever its case, and its
	// password hash, empty for an account without password (OIDC). It
	// returns ErrNotFound when no account has this address.
	Credentials(ctx context.Context, email string) (Account, string, error)
	// AccountByIdentity returns the account of an external identity, or
	// ErrNotFound.
	AccountByIdentity(ctx context.Context, issuer, subject string) (Account, error)
	// CreateAccountWithIdentity adds an account without password and links
	// identity to it, both or neither. It returns ErrEmailTaken or
	// ErrIdentityTaken.
	CreateAccountWithIdentity(ctx context.Context, identity Identity) (Account, error)
	// CreateSession records a new session, with its account, creation date
	// and date of last use.
	CreateSession(ctx context.Context, session Session) error
	// Session returns the session of tokenHash, or ErrNotFound.
	Session(ctx context.Context, tokenHash TokenHash) (Session, error)
	// TouchSession sets the date of last use of a session.
	TouchSession(ctx context.Context, tokenHash TokenHash, at time.Time) error
	// DeleteSession removes a session. An unknown one is not an error.
	DeleteSession(ctx context.Context, tokenHash TokenHash) error
}
