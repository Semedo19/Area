package auth_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"area/server/internal/auth"
	"area/server/internal/auth/authtest"
)

const (
	email    = "alice@example.com"
	password = "correct horse battery"
)

// clock is a settable time, for the expiry of sessions.
type clock struct{ now time.Time }

func (c *clock) Now() time.Time           { return c.now }
func (c *clock) Advance(by time.Duration) { c.now = c.now.Add(by) }

// discard drops the logs of the tests that do not look at them.
var discard = slog.New(slog.DiscardHandler)

// newService returns a service on an empty in-memory store, with its clock.
func newService() (*auth.Service, *authtest.Store, *clock) {
	service, store, c, _ := newMailedService()
	return service, store, c
}

// newMailedService is newService, with the e-mails it sends.
func newMailedService() (*auth.Service, *authtest.Store, *clock, *authtest.Mailer) {
	store, mailer := authtest.NewStore(), &authtest.Mailer{}
	service := auth.NewService(store, mailer, authtest.Inline{}, discard)
	c := &clock{now: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
	service.SetClock(c.Now)
	return service, store, c, mailer
}

// registered returns a service that holds the account of email, confirmed.
func registered(t *testing.T) (*auth.Service, *authtest.Store, *clock) {
	t.Helper()
	service, store, c, mailer := newMailedService()
	registerConfirmed(t, service, mailer)
	return service, store, c
}

// registerConfirmed creates the account of email and opens its link.
func registerConfirmed(t *testing.T, service *auth.Service, mailer *authtest.Mailer) {
	t.Helper()
	if _, err := service.Register(t.Context(), email, password, auth.French); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := service.ConfirmAccount(t.Context(), mailer.LastTo(t, email).Token, password); err != nil {
		t.Fatalf("ConfirmAccount: %v", err)
	}
}

func TestLoginWithTheRightPasswordOpensASession(t *testing.T) {
	service, _, _ := registered(t)

	token, err := service.Login(t.Context(), email, password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	session, err := service.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if session.Account.Email != email {
		t.Fatalf("session of %q, want %q", session.Account.Email, email)
	}
}

func TestLoginIgnoresTheCaseOfTheAddress(t *testing.T) {
	service, _, _ := registered(t)

	if _, err := service.Login(t.Context(), "Alice@Example.COM", password); err != nil {
		t.Fatalf("Login: %v", err)
	}
}

func TestLoginRefusesAWrongPassword(t *testing.T) {
	service, store, _ := registered(t)

	_, err := service.Login(t.Context(), email, "wrong horse battery")

	if !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials", err)
	}
	if n := store.SessionCount(); n != 0 {
		t.Fatalf("%d sessions opened, want none", n)
	}
}

func TestLoginRefusesAnUnknownAddressLikeAWrongPassword(t *testing.T) {
	service, store, _ := registered(t)

	_, err := service.Login(t.Context(), "bob@example.com", password)

	if !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials", err)
	}
	if n := store.SessionCount(); n != 0 {
		t.Fatalf("%d sessions opened, want none", n)
	}
}

// unreachableStore fails every lookup of credentials, as PostgreSQL does for
// an address with a NUL byte.
type unreachableStore struct{ auth.Store }

func (unreachableStore) Credentials(context.Context, string) (auth.Credentials, error) {
	return auth.Credentials{}, errors.New("credentials looked up")
}

func TestLoginRefusesAnInvalidAddressWithoutLookingItUp(t *testing.T) {
	service := auth.NewService(unreachableStore{authtest.NewStore()}, &authtest.Mailer{}, authtest.Inline{}, discard)

	for _, address := range []string{"alice\x00@example.com", "alice", strings.Repeat("a", 250) + "@example.com"} {
		if _, err := service.Login(t.Context(), address, password); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("address %q: got %v, want ErrInvalidCredentials", address, err)
		}
	}
}

func TestLoginRefusesAPasswordOutOfBounds(t *testing.T) {
	service, _, _ := registered(t)

	for _, candidate := range []string{"short", string(make([]byte, auth.MaxPasswordLength+1))} {
		if _, err := service.Login(t.Context(), email, candidate); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("password of %d bytes: got %v, want ErrInvalidCredentials", len(candidate), err)
		}
	}
}

func TestRegisterRefusesATakenAddressWhateverItsCase(t *testing.T) {
	service, _, _ := registered(t)

	_, err := service.Register(t.Context(), "ALICE@example.com", "another password", auth.French)

	if !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("got %v, want ErrEmailTaken", err)
	}
}

func TestRegisterReportsEveryViolation(t *testing.T) {
	service, _, _ := newService()

	_, err := service.Register(t.Context(), "alice", "short", auth.French)

	var invalid *auth.ValidationError
	if !errors.As(err, &invalid) || len(invalid.Violations) != 2 {
		t.Fatalf("got %v, want a ValidationError on the address and the password", err)
	}
}

func TestRegisterNeverStoresThePassword(t *testing.T) {
	service, store, _ := newService()
	if _, err := service.Register(t.Context(), email, password, auth.French); err != nil {
		t.Fatalf("Register: %v", err)
	}

	stored, err := store.Credentials(t.Context(), email)
	hash := stored.PasswordHash
	if err != nil {
		t.Fatalf("Credentials: %v", err)
	}
	if hash == password || hash == "" {
		t.Fatalf("stored hash = %q, want an Argon2id hash", hash)
	}
	if match, err := auth.VerifyPassword(hash, password); err != nil || !match {
		t.Fatalf("the stored hash does not verify the password: %t, %v", match, err)
	}
}

func TestAuthenticateRefusesAnUnknownOrMalformedToken(t *testing.T) {
	service, _, _ := registered(t)

	for _, token := range []string{"", "not-a-token", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		if _, err := service.Authenticate(t.Context(), token); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("token %q: got %v, want ErrUnauthenticated", token, err)
		}
	}
}

func TestSessionExpiresAfter14DaysWithoutUse(t *testing.T) {
	service, store, c := registered(t)
	token, err := service.Login(t.Context(), email, password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	c.Advance(auth.IdleTimeout - time.Minute)
	if _, err := service.Authenticate(t.Context(), token); err != nil {
		t.Fatalf("just before 14 days: %v", err)
	}
	c.Advance(auth.IdleTimeout)
	if _, err := service.Authenticate(t.Context(), token); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("14 days after the last use: got %v, want ErrUnauthenticated", err)
	}
	if n := store.SessionCount(); n != 0 {
		t.Fatalf("%d sessions left, want the expired one deleted", n)
	}
}

func TestSessionExpires30DaysAfterTheLoginEvenWhenUsed(t *testing.T) {
	service, _, c := registered(t)
	token, err := service.Login(t.Context(), email, password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	for day := 1; day < 30; day++ {
		c.Advance(24 * time.Hour)
		if _, err := service.Authenticate(t.Context(), token); err != nil {
			t.Fatalf("day %d: %v", day, err)
		}
	}
	c.Advance(24 * time.Hour)
	if _, err := service.Authenticate(t.Context(), token); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("day 30: got %v, want ErrUnauthenticated", err)
	}
}

func TestSessionUseIsRecordedAtMostOnceAnHour(t *testing.T) {
	service, _, c := registered(t)
	token, err := service.Login(t.Context(), email, password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	opened := c.Now()

	c.Advance(auth.TouchInterval - time.Minute)
	session, err := service.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if !session.LastSeenAt.Equal(opened) {
		t.Fatalf("last use rewritten after %v: %v", auth.TouchInterval-time.Minute, session.LastSeenAt)
	}

	c.Advance(2 * time.Minute)
	session, err = service.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if !session.LastSeenAt.Equal(c.Now()) {
		t.Fatalf("last use = %v after more than an hour, want %v", session.LastSeenAt, c.Now())
	}
}

func TestLogoutEndsTheSession(t *testing.T) {
	service, _, _ := registered(t)
	token, err := service.Login(t.Context(), email, password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	session, err := service.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}

	if err := service.Logout(t.Context(), session); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := service.Authenticate(t.Context(), token); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("after logout: got %v, want ErrUnauthenticated", err)
	}
}

// failingWrites keeps accounts and sessions like authtest.Store, but fails to
// touch or delete a session, as PostgreSQL does when the connection drops.
type failingWrites struct{ *authtest.Store }

var errConnectionLost = errors.New("connection lost")

func (failingWrites) TouchSession(context.Context, auth.TokenHash, time.Time) error {
	return errConnectionLost
}

func (failingWrites) DeleteSession(context.Context, auth.TokenHash) error {
	return errConnectionLost
}

// loggedIn returns a service on failingWrites, with its clock, the text of
// its logs, and the token of a session of the account of email.
func loggedIn(t *testing.T) (*auth.Service, *clock, *bytes.Buffer, string) {
	t.Helper()
	logs := &bytes.Buffer{}
	mailer := &authtest.Mailer{}
	service := auth.NewService(failingWrites{authtest.NewStore()}, mailer, authtest.Inline{}, slog.New(slog.NewTextHandler(logs, nil)))
	c := &clock{now: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
	service.SetClock(c.Now)
	registerConfirmed(t, service, mailer)
	token, err := service.Login(t.Context(), email, password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	return service, c, logs, token
}

// wantWarning fails unless logs hold message as a warning, with the error of
// the store and without the token.
func wantWarning(t *testing.T, logs *bytes.Buffer, message, token string) {
	t.Helper()
	text := logs.String()
	if !strings.Contains(text, "level=WARN") || !strings.Contains(text, message) ||
		!strings.Contains(text, errConnectionLost.Error()) {
		t.Fatalf("logs = %q, want a warning %q with the error", text, message)
	}
	if strings.Contains(text, token) {
		t.Fatalf("logs hold the token: %q", text)
	}
}

func TestSessionStaysValidWhenItsUseCannotBeRecorded(t *testing.T) {
	service, c, logs, token := loggedIn(t)
	opened := c.Now()

	c.Advance(auth.TouchInterval + time.Minute)
	session, err := service.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if !session.LastSeenAt.Equal(opened) {
		t.Fatalf("last use = %v, want %v: it was not recorded", session.LastSeenAt, opened)
	}
	wantWarning(t, logs, "cannot record the use of a session", token)
}

func TestExpiredSessionIsRefusedEvenWhenItCannotBeDeleted(t *testing.T) {
	service, c, logs, token := loggedIn(t)

	c.Advance(auth.IdleTimeout)
	if _, err := service.Authenticate(t.Context(), token); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("got %v, want ErrUnauthenticated", err)
	}
	wantWarning(t, logs, "cannot delete an expired session", token)
}

func TestReloginEndsThePreviousSession(t *testing.T) {
	service, store, _ := registered(t)
	previous, err := service.Login(t.Context(), email, password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	token, err := service.Relogin(t.Context(), email, password, previous)
	if err != nil {
		t.Fatalf("Relogin: %v", err)
	}
	if _, err := service.Authenticate(t.Context(), previous); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("previous session: got %v, want ErrUnauthenticated", err)
	}
	if _, err := service.Authenticate(t.Context(), token); err != nil {
		t.Fatalf("new session: %v", err)
	}
	if got := store.SessionCount(); got != 1 {
		t.Fatalf("%d sessions kept, want 1", got)
	}
}

func TestReloginWithAWrongPasswordKeepsThePreviousSession(t *testing.T) {
	service, _, _ := registered(t)
	previous, err := service.Login(t.Context(), email, password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	if _, err := service.Relogin(t.Context(), email, "wrong password", previous); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials", err)
	}
	if _, err := service.Authenticate(t.Context(), previous); err != nil {
		t.Fatalf("previous session: %v", err)
	}
}

func TestReloginWithoutPreviousOrWithAMalformedOneOpensASession(t *testing.T) {
	for _, previous := range []string{"", "not a token"} {
		service, store, _ := registered(t)
		token, err := service.Relogin(t.Context(), email, password, previous)
		if err != nil {
			t.Fatalf("previous %q: Relogin: %v", previous, err)
		}
		if _, err := service.Authenticate(t.Context(), token); err != nil || store.SessionCount() != 1 {
			t.Fatalf("previous %q: Authenticate: %v, %d sessions, want 1", previous, err, store.SessionCount())
		}
	}
}

func TestReloginSucceedsWhenThePreviousSessionCannotBeDeleted(t *testing.T) {
	service, _, logs, previous := loggedIn(t)

	token, err := service.Relogin(t.Context(), email, password, previous)
	if err != nil {
		t.Fatalf("Relogin: %v", err)
	}
	if token == "" || token == previous {
		t.Fatalf("Relogin gave %q, want a new token", token)
	}
	wantWarning(t, logs, "cannot delete the session replaced by a login", previous)
}
