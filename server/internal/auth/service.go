package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"time"
)

// Lifetimes of a session (ADR 0008).
const (
	// IdleTimeout: a session unused for this long has expired.
	IdleTimeout = 14 * 24 * time.Hour
	// MaxLifetime: a session has expired this long after the login, used or
	// not.
	MaxLifetime = 30 * 24 * time.Hour
	// TouchInterval: the date of last use is written at most this often, not
	// on every request.
	TouchInterval = time.Hour
)

// dummyHash is hashed against when an address has no account, or an account
// has no password: the time of the answer then does not tell whether the
// address has an account. It is computed once, by the first NewService.
var dummyHash = sync.OnceValues(func() (string, error) {
	return HashPassword("dummy password of no account")
})

// Service registers accounts and opens, checks and closes sessions.
type Service struct {
	store      Store
	mailer     Mailer
	background Background
	logger     *slog.Logger
	now        func() time.Time
	// hashing holds one slot per password being hashed. Each hash takes
	// argonMemoryKiB: without a bound, a burst of logins could exhaust the
	// memory of the service (ADR 0020).
	hashing chan struct{}
}

// NewService returns a Service that keeps its data in store, sends the
// confirmation links through mailer, in background, and reports to logger the
// writes it fails without failing the request. It hashes at most one password
// per CPU at a time.
func NewService(store Store, mailer Mailer, background Background, logger *slog.Logger) *Service {
	// Computed now rather than on the first login with an unknown address,
	// which would otherwise take twice as long as the others. An error is
	// kept, and returned by that login.
	_, _ = dummyHash()
	return &Service{
		store:      store,
		mailer:     mailer,
		background: background,
		logger:     logger,
		now:        time.Now,
		hashing:    make(chan struct{}, runtime.GOMAXPROCS(0)),
	}
}

// Register creates an account and sends its confirmation link, in language: it
// cannot log in before. An account of the same address that was never
// confirmed is replaced, since it may belong to someone else: its password and
// its link stop working. Register returns a *ValidationError listing every
// broken rule, or ErrEmailTaken when the account is confirmed.
func (s *Service) Register(ctx context.Context, email, password string, language Language) (Account, error) {
	if err := validateRegistration(email, password); err != nil {
		return Account{}, err
	}
	var hash string
	err := s.withHashing(ctx, func() error {
		var err error
		hash, err = HashPassword(password)
		return err
	})
	if err != nil {
		return Account{}, fmt.Errorf("hash password: %w", err)
	}
	token, confirmation, err := s.newConfirmation()
	if err != nil {
		return Account{}, err
	}
	account, err := s.store.Register(ctx, email, hash, confirmation)
	if err != nil {
		return Account{}, fmt.Errorf("create account: %w", err)
	}
	s.sendConfirmation(ConfirmationMail{To: account.Email, Token: token, Language: language})
	return account, nil
}

// Login checks a password and opens a session. It returns the token to give
// the client, or ErrInvalidCredentials, whether the address is unknown or
// the password wrong. With the right password, an account that is not
// confirmed gives ErrNotConfirmed.
func (s *Service) Login(ctx context.Context, email, password string) (string, error) {
	// Out of the bounds of a registration, the password cannot be right: it
	// is refused without being hashed (contract, POST /auth/session).
	if _, ok := passwordLengthRule(password); !ok {
		return "", ErrInvalidCredentials
	}
	credentials, err := s.credentials(ctx, email)
	if err != nil {
		return "", err
	}
	match, err := s.verify(ctx, credentials.PasswordHash, password)
	if err != nil {
		return "", err
	}
	if !match {
		return "", ErrInvalidCredentials
	}
	if !credentials.Confirmed {
		return "", ErrNotConfirmed
	}
	return s.openSession(ctx, credentials.Account)
}

// Relogin is Login for a client that may already hold a session, whose token
// is previous (empty when it holds none). Once the new session is open, the
// previous one is deleted: the client replaces its token and could not end
// that session any more. A wrong password leaves it as it was. Failing to
// delete it does not fail the login: it is logged, and the session expires on
// its own.
func (s *Service) Relogin(ctx context.Context, email, password, previous string) (string, error) {
	token, err := s.Login(ctx, email, password)
	if err != nil {
		return "", err
	}
	s.deleteReplaced(ctx, previous)
	return token, nil
}

// IdentityLogin opens a session for an external identity, proved by the OIDC
// provider (ADR 0008, ADR 0029). A known identity logs into its account. An
// unknown one gets a new account without password, or takes over the account
// of its address if it was never confirmed (ADR 0034). A confirmed one gives
// ErrEmailTaken, since an address never links an identity: LinkIdentity does,
// from the account. An address that registration would refuse gives
// ErrInvalidIdentity. previous is the token of the session that the new one
// replaces, as for Relogin, or empty.
func (s *Service) IdentityLogin(ctx context.Context, identity Identity, previous string) (string, error) {
	account, err := s.accountOf(ctx, identity)
	if err != nil {
		return "", err
	}
	token, err := s.openSession(ctx, account)
	if err != nil {
		return "", err
	}
	s.deleteReplaced(ctx, previous)
	return token, nil
}

// accountOf returns the account of identity, created if it has none.
func (s *Service) accountOf(ctx context.Context, identity Identity) (Account, error) {
	account, err := s.store.AccountByIdentity(ctx, identity.Issuer, identity.Subject)
	if !errors.Is(err, ErrNotFound) {
		return account, wrap("read the account of an identity", err)
	}
	if !validEmail(identity.Email) {
		return Account{}, ErrInvalidIdentity
	}
	account, err = s.store.CreateAccountWithIdentity(ctx, identity)
	if errors.Is(err, ErrEmailTaken) || errors.Is(err, ErrIdentityTaken) {
		return s.accountOfConcurrentLogin(ctx, identity, err)
	}
	return account, wrap("create the account of an identity", err)
}

// accountOfConcurrentLogin returns the account that another first login of
// identity created, once the creation of identity failed with taken. Both
// carry the same address in general: PostgreSQL then refuses the address
// before the identity, so ErrEmailTaken is checked too. It stays the answer
// only if the identity still has no account: the address is another one's.
func (s *Service) accountOfConcurrentLogin(ctx context.Context, identity Identity, taken error) (Account, error) {
	account, err := s.store.AccountByIdentity(ctx, identity.Issuer, identity.Subject)
	if errors.Is(err, ErrNotFound) && errors.Is(taken, ErrEmailTaken) {
		return Account{}, ErrEmailTaken
	}
	return account, wrap("read the account of an identity", err)
}

// deleteReplaced deletes the session of token, replaced by a login: the
// client replaces its token and could not end that session any more. A
// malformed or empty token is none. Failing to delete it does not fail the
// login: it is logged, and the session expires on its own.
func (s *Service) deleteReplaced(ctx context.Context, token string) {
	hash, ok := hashToken(token)
	if !ok {
		return
	}
	if err := s.store.DeleteSession(ctx, hash); err != nil {
		s.logger.WarnContext(ctx, "cannot delete the session replaced by a login", slog.Any("error", err))
	}
}

// wrap adds context to err, and keeps nil as it is. The errors of this
// package stay comparable with errors.Is.
func wrap(context string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", context, err)
}

// credentials returns the credentials of email. An address without account, or
// that registration would refuse, gives empty ones, without hash: the latter
// is not even looked up, since PostgreSQL rejects some of them (a NUL byte),
// which would answer 500 instead of invalid_credentials.
func (s *Service) credentials(ctx context.Context, email string) (Credentials, error) {
	if !validEmail(email) {
		return Credentials{}, nil
	}
	credentials, err := s.store.Credentials(ctx, email)
	if errors.Is(err, ErrNotFound) {
		return Credentials{}, nil
	}
	if err != nil {
		return Credentials{}, fmt.Errorf("read credentials: %w", err)
	}
	return credentials, nil
}

// verify reports whether password matches hash. An empty hash never matches,
// but a dummy one is still hashed, so that the answer takes the same time.
func (s *Service) verify(ctx context.Context, hash, password string) (bool, error) {
	known := hash != ""
	if !known {
		dummy, err := dummyHash()
		if err != nil {
			return false, fmt.Errorf("hash dummy password: %w", err)
		}
		hash = dummy
	}
	var match bool
	err := s.withHashing(ctx, func() error {
		var err error
		match, err = VerifyPassword(hash, password)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("verify password: %w", err)
	}
	return known && match, nil
}

func (s *Service) openSession(ctx context.Context, account Account) (string, error) {
	token, hash, err := newToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	session := Session{TokenHash: hash, Account: account, CreatedAt: now, LastSeenAt: now}
	if err := s.store.CreateSession(ctx, session); err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	return token, nil
}

// Authenticate returns the session of a token sent by a client, and records
// its use. It returns ErrUnauthenticated when the token is malformed,
// unknown or expired; an expired session is deleted on the way.
//
// Once the session is read, the answer no longer depends on a write: failing
// to delete an expired session, or to record a use, is logged and the request
// goes on. A use not recorded can only make the session expire sooner.
func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	hash, ok := hashToken(token)
	if !ok {
		return Session{}, ErrUnauthenticated
	}
	session, err := s.store.Session(ctx, hash)
	if errors.Is(err, ErrNotFound) {
		return Session{}, ErrUnauthenticated
	}
	if err != nil {
		return Session{}, fmt.Errorf("read session: %w", err)
	}

	now := s.now()
	if expired(session, now) {
		if err := s.store.DeleteSession(ctx, hash); err != nil {
			s.logger.WarnContext(ctx, "cannot delete an expired session", slog.Any("error", err))
		}
		return Session{}, ErrUnauthenticated
	}
	if now.Sub(session.LastSeenAt) < TouchInterval {
		return session, nil
	}
	if err := s.store.TouchSession(ctx, hash, now); err != nil {
		s.logger.WarnContext(ctx, "cannot record the use of a session", slog.Any("error", err))
		return session, nil
	}
	touched := session
	touched.LastSeenAt = now
	return touched, nil
}

func expired(session Session, now time.Time) bool {
	return now.Sub(session.LastSeenAt) >= IdleTimeout || now.Sub(session.CreatedAt) >= MaxLifetime
}

// Logout deletes a session.
func (s *Service) Logout(ctx context.Context, session Session) error {
	if err := s.store.DeleteSession(ctx, session.TokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// withHashing runs hash once a hashing slot is free, or gives up when ctx
// ends first.
func (s *Service) withHashing(ctx context.Context, hash func() error) error {
	select {
	case s.hashing <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("wait for a hashing slot: %w", ctx.Err())
	}
	defer func() { <-s.hashing }()
	return hash()
}
