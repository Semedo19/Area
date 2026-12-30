package auth_test

import (
	"context"
	"errors"
	"testing"

	"area/server/internal/auth"
	"area/server/internal/auth/authtest"
)

// The login by an external identity (ADR 0008, ADR 0029), on the in-memory
// store. postgres_identity_test.go checks the real store.

const issuer = "https://issuer.example"

func identity(subject, address string) auth.Identity {
	return auth.Identity{Issuer: issuer, Subject: subject, Email: address}
}

// sessionAccount returns the account of the session of token, or fails the
// test.
func sessionAccount(t *testing.T, service *auth.Service, token string) auth.Account {
	t.Helper()
	session, err := service.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	return session.Account
}

func TestIdentityLoginCreatesAnAccountWithoutPassword(t *testing.T) {
	service, store, _ := newService()

	token, err := service.IdentityLogin(t.Context(), identity("sub-1", email), "")
	if err != nil {
		t.Fatalf("IdentityLogin: %v", err)
	}

	if got := sessionAccount(t, service, token); got.Email != email {
		t.Fatalf("account email = %q, want %q", got.Email, email)
	}
	if got, err := store.Credentials(t.Context(), email); err != nil || got.PasswordHash != "" || !got.Confirmed {
		t.Fatalf("Credentials = %+v, %v, want a confirmed account without password", got, err)
	}
	if _, err := service.Login(t.Context(), email, password); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("password login: got %v, want ErrInvalidCredentials", err)
	}
}

// The identity finds the account, whatever address the provider gives later.
func TestIdentityLoginFindsTheAccountByIdentityNotByAddress(t *testing.T) {
	service, _, _ := newService()
	first, err := service.IdentityLogin(t.Context(), identity("sub-1", email), "")
	if err != nil {
		t.Fatalf("first IdentityLogin: %v", err)
	}

	again, err := service.IdentityLogin(t.Context(), identity("sub-1", "new-address@example.com"), "")
	if err != nil {
		t.Fatalf("second IdentityLogin: %v", err)
	}

	if a, b := sessionAccount(t, service, first), sessionAccount(t, service, again); a.ID != b.ID {
		t.Fatalf("second login reached account %s, want %s", b.ID, a.ID)
	}
}

// An address never links an identity: the owner of the local account links it
// from the account, once logged in (ADR 0034).
func TestIdentityLoginRefusesTheAddressOfAnotherAccount(t *testing.T) {
	service, _, _ := registered(t)

	_, err := service.IdentityLogin(t.Context(), identity("sub-1", "ALICE@example.com"), "")

	if !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("got %v, want ErrEmailTaken", err)
	}
}

func TestIdentityLoginRefusesAnAddressThatRegistrationWouldRefuse(t *testing.T) {
	for _, address := range []string{"", "not an address", "Alice <alice@example.com>"} {
		service, store, _ := newService()

		_, err := service.IdentityLogin(t.Context(), identity("sub-1", address), "")

		if !errors.Is(err, auth.ErrInvalidIdentity) {
			t.Fatalf("address %q: got %v, want ErrInvalidIdentity", address, err)
		}
		if _, err := store.AccountByIdentity(t.Context(), issuer, "sub-1"); !errors.Is(err, auth.ErrNotFound) {
			t.Fatalf("address %q: an account was created (%v)", address, err)
		}
	}
}

func TestIdentityLoginEndsThePreviousSession(t *testing.T) {
	service, store, _ := registered(t)
	previous, err := service.Login(t.Context(), email, password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	token, err := service.IdentityLogin(t.Context(), identity("sub-1", "bob@example.com"), previous)
	if err != nil {
		t.Fatalf("IdentityLogin: %v", err)
	}

	if _, err := service.Authenticate(t.Context(), previous); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("previous session: got %v, want ErrUnauthenticated", err)
	}
	if sessionAccount(t, service, token).Email != "bob@example.com" || store.SessionCount() != 1 {
		t.Fatalf("want only the new session, on the account of the identity")
	}
}

// racingStore creates the account of an identity, then answers as if another
// first login of that identity had won the race, with err: ErrEmailTaken when
// both carry the same address, as in PostgreSQL, ErrIdentityTaken when the
// address changed between them.
type racingStore struct {
	*authtest.Store
	err error
}

func (s racingStore) CreateAccountWithIdentity(ctx context.Context, identity auth.Identity) (auth.Account, error) {
	if _, err := s.Store.CreateAccountWithIdentity(ctx, identity); err != nil {
		return auth.Account{}, err
	}
	return auth.Account{}, s.err
}

func TestIdentityLoginJoinsTheAccountCreatedByAConcurrentLogin(t *testing.T) {
	for _, taken := range []error{auth.ErrEmailTaken, auth.ErrIdentityTaken} {
		t.Run(taken.Error(), func(t *testing.T) {
			store := racingStore{authtest.NewStore(), taken}
			service := auth.NewService(store, &authtest.Mailer{}, authtest.Inline{}, discard)

			token, err := service.IdentityLogin(t.Context(), identity("sub-1", email), "")
			if err != nil {
				t.Fatalf("IdentityLogin: %v", err)
			}

			want, err := store.AccountByIdentity(t.Context(), issuer, "sub-1")
			if err != nil {
				t.Fatalf("AccountByIdentity: %v", err)
			}
			if got := sessionAccount(t, service, token); got.ID != want.ID {
				t.Fatalf("session on account %s, want %s", got.ID, want.ID)
			}
		})
	}
}
