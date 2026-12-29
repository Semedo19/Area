// Package auth holds the local accounts and the sessions of the clients
// (ADR 0008): registration, confirmation of the address by a single-use link
// (ADR 0030), login with a password hashed by Argon2id (ADR 0020), and opaque session tokens of which only the SHA-256 is stored.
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
	// A registration only meets it for a confirmed account.
	ErrEmailTaken = errors.New("email already registered")
	// ErrInvalidCredentials: unknown address or wrong password. The two are
	// never told apart. For a confirmation, whose link is valid: wrong
	// password.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrNotConfirmed: the password is right, but the link sent to the
	// address was never opened.
	ErrNotConfirmed = errors.New("account not confirmed")
	// ErrInvalidConfirmation: confirmation token unknown, malformed, expired,
	// replaced or already used. The cases are never told apart.
	ErrInvalidConfirmation = errors.New("invalid confirmation token")
	// ErrUnauthenticated: session token unknown, malformed, expired or
	// deleted.
	ErrUnauthenticated = errors.New("unauthenticated")
	// ErrNotFound: a Store found no such account, session or confirmation.
	ErrNotFound = errors.New("not found")
	// ErrIdentityTaken: an account already has this external identity. Two
	// first logins of one identity at once: the second one finds the
	// account of the first.
	ErrIdentityTaken = errors.New("identity already linked")
	// ErrAccountLinked: the account already has an identity of this issuer,
	// one at most (ADR 0034).
	ErrAccountLinked = errors.New("account already linked to an identity")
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

// Credentials are what a login checks.
type Credentials struct {
	Account Account
	// PasswordHash is empty for an account without password (OIDC).
	PasswordHash string
	// Confirmed tells whether the address was confirmed.
	Confirmed bool
}

// Identity is an external identity, proved by an OIDC provider (ADR 0008):
// the pair (Issuer, Subject) finds its account, never Email.
type Identity struct {
	// Issuer is the issuer of the configuration, not the claim of the token.
	Issuer  string
	Subject string
	// Email is the address the provider gave and verified, used only to create
	// the account, or to take over one never confirmed (ADR 0034).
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
	// Register adds an account to confirm, with its link, both or neither.
	// passwordHash is in the format of HashPassword. The address of an
	// account never confirmed is free: that account takes the new address,
	// password and link. The one of a confirmed account gives ErrEmailTaken.
	Register(ctx context.Context, email, passwordHash string, confirmation Confirmation) (Account, error)
	// PasswordToConfirm returns the password hash of the account that the link
	// of tokenHash would confirm at now, or ErrNotFound when there is none.
	PasswordToConfirm(ctx context.Context, tokenHash TokenHash, now time.Time) (string, error)
	// ConfirmAccount confirms the account of the link of tokenHash and
	// deletes the link, both or neither. It returns ErrNotFound when no
	// account to confirm has this link, or when it has expired at now.
	ConfirmAccount(ctx context.Context, tokenHash TokenHash, now time.Time) error
	// ReplaceConfirmation gives a new link to the account of email, whatever
	// its case, and returns the address as registered. It returns ErrNotFound
	// when no account to confirm has this address.
	ReplaceConfirmation(ctx context.Context, email string, confirmation Confirmation) (string, error)
	// Credentials returns the credentials of the account of email, whatever
	// its case, or ErrNotFound when no account has this address.
	Credentials(ctx context.Context, email string) (Credentials, error)
	// AccountByIdentity returns the account of an external identity, or
	// ErrNotFound.
	AccountByIdentity(ctx context.Context, issuer, subject string) (Account, error)
	// CreateAccountWithIdentity adds an account without password, already
	// confirmed, and links identity to it, both or neither. An account of the
	// same address never confirmed is taken over: it loses its password and
	// its link. It returns ErrEmailTaken, when the account of the address is
	// confirmed, or ErrIdentityTaken.
	CreateAccountWithIdentity(ctx context.Context, identity Identity) (Account, error)
	// HasIdentity reports whether the account of userID has an identity of
	// issuer.
	HasIdentity(ctx context.Context, userID uuid.UUID, issuer string) (bool, error)
	// LinkIdentity links identity to the account of userID. It returns
	// ErrIdentityTaken when any account has it, or ErrAccountLinked when this
	// one has another of the same issuer.
	LinkIdentity(ctx context.Context, userID uuid.UUID, identity Identity) error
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
