package auth_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"area/server/internal/auth"
	"area/server/internal/auth/authtest"
)

// The confirmation of the accounts (ADR 0030), on the in-memory store.
// postgres_confirmation_test.go checks the real store.

// toConfirm returns a service that holds the account of email, whose link was
// not opened yet.
func toConfirm(t *testing.T) (*auth.Service, *clock, *authtest.Mailer) {
	t.Helper()
	service, _, c, mailer := newMailedService()
	if _, err := service.Register(t.Context(), email, password, auth.French); err != nil {
		t.Fatalf("Register: %v", err)
	}
	return service, c, mailer
}

func wantLogin(t *testing.T, service *auth.Service, password string, want error) {
	t.Helper()
	if _, err := service.Login(t.Context(), email, password); !errors.Is(err, want) {
		t.Fatalf("Login: got %v, want %v", err, want)
	}
}

func wantConfirm(t *testing.T, service *auth.Service, token, password string, want error) {
	t.Helper()
	if err := service.ConfirmAccount(t.Context(), token, password); !errors.Is(err, want) {
		t.Fatalf("ConfirmAccount: got %v, want %v", err, want)
	}
}

func TestLoginIsRefusedUntilTheLinkIsOpened(t *testing.T) {
	service, _, mailer := toConfirm(t)

	// Only the right password learns that the account waits for its link.
	wantLogin(t, service, "wrong horse battery", auth.ErrInvalidCredentials)
	wantLogin(t, service, password, auth.ErrNotConfirmed)
	wantConfirm(t, service, mailer.LastTo(t, email).Token, password, nil)
	wantLogin(t, service, password, nil)
}

func TestALinkWorksOnce(t *testing.T) {
	service, _, mailer := toConfirm(t)
	token := mailer.LastTo(t, email).Token
	wantConfirm(t, service, token, password, nil)

	wantConfirm(t, service, token, password, auth.ErrInvalidConfirmation)
}

func TestAWrongPasswordKeepsTheLink(t *testing.T) {
	service, _, mailer := toConfirm(t)
	token := mailer.LastTo(t, email).Token

	for _, wrong := range []string{"wrong horse battery", "", "short", strings.Repeat("x", 129)} {
		wantConfirm(t, service, token, wrong, auth.ErrInvalidCredentials)
	}
	wantLogin(t, service, password, auth.ErrNotConfirmed)
	wantConfirm(t, service, token, password, nil)
}

// Someone registers with the address of another person, who asks for a new
// link: opening it must not confirm the password of that someone, and the
// address stays free for its owner.
func TestALinkNeverConfirmsThePasswordOfSomeoneElse(t *testing.T) {
	service, _, mailer := toConfirm(t)
	const intruder = "intruder password"
	if _, err := service.Register(t.Context(), email, intruder, auth.French); err != nil {
		t.Fatalf("second Register: %v", err)
	}
	service.ResendConfirmation(email, auth.French)

	wantConfirm(t, service, mailer.LastTo(t, email).Token, password, auth.ErrInvalidCredentials)
	wantLogin(t, service, intruder, auth.ErrNotConfirmed)

	if _, err := service.Register(t.Context(), email, password, auth.French); err != nil {
		t.Fatalf("third Register: %v", err)
	}
	wantConfirm(t, service, mailer.LastTo(t, email).Token, password, nil)
	wantLogin(t, service, password, nil)
	wantLogin(t, service, intruder, auth.ErrInvalidCredentials)
}

func TestALinkExpires(t *testing.T) {
	service, c, mailer := toConfirm(t)

	c.Advance(auth.ConfirmationLifetime)

	wantConfirm(t, service, mailer.LastTo(t, email).Token, password, auth.ErrInvalidConfirmation)
	wantLogin(t, service, password, auth.ErrNotConfirmed)
}

func TestConfirmRefusesAnUnknownOrMalformedToken(t *testing.T) {
	service, _, _ := toConfirm(t)

	for _, token := range []string{"", "not-a-token", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		wantConfirm(t, service, token, password, auth.ErrInvalidConfirmation)
	}
}

func TestResendReplacesTheLink(t *testing.T) {
	service, c, mailer := toConfirm(t)
	first := mailer.LastTo(t, email).Token
	c.Advance(auth.ConfirmationLifetime)

	// Sent to the address as registered, whatever the case of the request.
	service.ResendConfirmation("ALICE@example.com", auth.English)

	second := mailer.LastTo(t, email)
	if second.Token == first || second.Language != auth.English {
		t.Fatalf("second e-mail = %+v, want another link, in English", second)
	}
	wantConfirm(t, service, first, password, auth.ErrInvalidConfirmation)
	wantConfirm(t, service, second.Token, password, nil)
}

func TestResendSendsNothingWithoutAnAccountToConfirm(t *testing.T) {
	service, _, _, mailer := newMailedService()
	registerConfirmed(t, service, mailer)
	sent := mailer.Count()

	for _, address := range []string{email, "bob@example.com", "not an address", "alice\x00@example.com"} {
		service.ResendConfirmation(address, auth.French)
	}

	if got := mailer.Count(); got != sent {
		t.Fatalf("%d e-mails sent, want none", got-sent)
	}
}

// held keeps the tasks instead of running them.
type held struct{ tasks []func(context.Context) error }

func (h *held) Add(_ string, task func(context.Context) error) { h.tasks = append(h.tasks, task) }

// The duration of the answer must not tell whether the address has an account:
// the account is looked up in the background.
func TestResendLooksTheAccountUpInTheBackground(t *testing.T) {
	background, mailer := &held{}, &authtest.Mailer{}
	service := auth.NewService(unreachableStore{authtest.NewStore()}, mailer, background, discard)

	service.ResendConfirmation(email, auth.French)

	if len(background.tasks) != 1 || mailer.Count() != 0 {
		t.Fatalf("%d tasks and %d e-mails, want one task, not run yet", len(background.tasks), mailer.Count())
	}
}

// Someone who registers with the address of another person must not block it:
// the next registration takes over, and the first password never works.
func TestRegisterReplacesAnAccountNeverConfirmed(t *testing.T) {
	service, _, mailer := toConfirm(t)
	first := mailer.LastTo(t, email).Token

	const another = "another password"
	if _, err := service.Register(t.Context(), email, another, auth.English); err != nil {
		t.Fatalf("second Register: %v", err)
	}

	wantConfirm(t, service, first, password, auth.ErrInvalidConfirmation)
	wantConfirm(t, service, mailer.LastTo(t, email).Token, another, nil)
	wantLogin(t, service, password, auth.ErrInvalidCredentials)
	wantLogin(t, service, another, nil)
}

func TestARefusedRegistrationSendsNothing(t *testing.T) {
	service, _, _, mailer := newMailedService()
	registerConfirmed(t, service, mailer)
	sent := mailer.Count()

	if _, err := service.Register(t.Context(), email, "another password", auth.French); !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("got %v, want ErrEmailTaken", err)
	}
	if got := mailer.Count(); got != sent {
		t.Fatalf("%d e-mails sent, want none", got-sent)
	}
}
