package auth_test

import (
	"errors"
	"testing"

	"area/server/internal/auth"
)

// The link of an identity to an existing account (ADR 0034), on the in-memory
// store. postgres_link_test.go checks the real store.

// linkable registers alice, and returns her account.
func linkable(t *testing.T) (*auth.Service, auth.Account) {
	t.Helper()
	service, _, _ := registered(t)
	token, err := service.Login(t.Context(), email, password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	return service, sessionAccount(t, service, token)
}

func TestALinkedIdentityLogsIntoTheAccount(t *testing.T) {
	service, alice := linkable(t)
	if err := service.CheckIdentityLink(t.Context(), alice, issuer, password); err != nil {
		t.Fatalf("CheckIdentityLink: %v", err)
	}

	// The address of the identity is another one: it does not count.
	if err := service.LinkIdentity(t.Context(), alice, identity("sub-1", "alice@home.example")); err != nil {
		t.Fatalf("LinkIdentity: %v", err)
	}

	token, err := service.IdentityLogin(t.Context(), identity("sub-1", "alice@home.example"), "")
	if err != nil {
		t.Fatalf("IdentityLogin: %v", err)
	}
	if got := sessionAccount(t, service, token); got != alice {
		t.Fatalf("session on %+v, want %+v", got, alice)
	}
	if _, err := service.Login(t.Context(), email, password); err != nil {
		t.Fatalf("the password no longer works: %v", err)
	}
}

func TestAnIdentityLinkNeedsThePassword(t *testing.T) {
	service, alice := linkable(t)
	for _, wrong := range []string{"", "short", "a wrong password"} {
		if err := service.CheckIdentityLink(t.Context(), alice, issuer, wrong); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("password %q: got %v, want ErrInvalidCredentials", wrong, err)
		}
	}
}

func TestHasIdentity(t *testing.T) {
	service, alice := linkable(t)
	want := func(issuer string, want bool) {
		t.Helper()
		if got, err := service.HasIdentity(t.Context(), alice, issuer); err != nil || got != want {
			t.Fatalf("HasIdentity(%s) = %t, %v, want %t", issuer, got, err, want)
		}
	}
	want(issuer, false)

	if err := service.LinkIdentity(t.Context(), alice, identity("sub-1", email)); err != nil {
		t.Fatal(err)
	}

	want(issuer, true)
	want("https://other.example", false)
}

// An account has one identity at most, whatever the password: an account
// created by an identity has none to give.
func TestAnAccountWithAnIdentityLinksNoOther(t *testing.T) {
	service, alice := linkable(t)
	if err := service.LinkIdentity(t.Context(), alice, identity("sub-1", email)); err != nil {
		t.Fatal(err)
	}

	if err := service.CheckIdentityLink(t.Context(), alice, issuer, "a wrong password"); !errors.Is(err, auth.ErrAccountLinked) {
		t.Fatalf("CheckIdentityLink: got %v, want ErrAccountLinked", err)
	}
	// Two links opened at once: the second one ends after the first.
	for _, subject := range []string{"sub-1", "sub-2"} {
		if err := service.LinkIdentity(t.Context(), alice, identity(subject, email)); !errors.Is(err, auth.ErrAccountLinked) {
			t.Fatalf("LinkIdentity(%s): got %v, want ErrAccountLinked", subject, err)
		}
	}
}

func TestAnIdentityOfAnotherAccountIsNotLinked(t *testing.T) {
	service, alice := linkable(t)
	token, err := service.IdentityLogin(t.Context(), identity("sub-bob", "bob@example.com"), "")
	if err != nil {
		t.Fatal(err)
	}
	bob := sessionAccount(t, service, token)

	err = service.LinkIdentity(t.Context(), alice, identity("sub-bob", "bob@example.com"))

	if !errors.Is(err, auth.ErrIdentityTaken) {
		t.Fatalf("got %v, want ErrIdentityTaken", err)
	}
	token, err = service.IdentityLogin(t.Context(), identity("sub-bob", "bob@example.com"), "")
	if err != nil || sessionAccount(t, service, token) != bob {
		t.Fatalf("the identity left its account (%v)", err)
	}
}

// Someone registers with the address of alice and never confirms it. Her first
// login with the provider gives her the account, and nothing to them: neither
// the password they chose nor the link they were sent works any more.
func TestAnIdentityTakesOverAnAccountNeverConfirmed(t *testing.T) {
	service, _, _, mailer := newMailedService()
	if _, err := service.Register(t.Context(), "ALICE@example.com", password, auth.French); err != nil {
		t.Fatal(err)
	}
	link := mailer.LastTo(t, "ALICE@example.com").Token

	token, err := service.IdentityLogin(t.Context(), identity("sub-1", email), "")
	if err != nil {
		t.Fatalf("IdentityLogin: %v", err)
	}

	if got := sessionAccount(t, service, token); got.Email != email {
		t.Fatalf("address = %q, want the one the provider verified, %q", got.Email, email)
	}
	if err := service.ConfirmAccount(t.Context(), link, password); !errors.Is(err, auth.ErrInvalidConfirmation) {
		t.Fatalf("old link: got %v, want ErrInvalidConfirmation", err)
	}
	if _, err := service.Login(t.Context(), email, password); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("old password: got %v, want ErrInvalidCredentials", err)
	}
}
