package oidc_test

import (
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"area/server/internal/auth"
	"area/server/internal/auth/authtest"
	"area/server/internal/oidc"
	"area/server/internal/oidc/oidctest"
)

// The rules of the login service, on in-memory stores and the fake provider.
// The flows through the API, clients included, are in package api.

const webOrigin = "http://localhost:4200"

func newService(t *testing.T, webOrigin string) (*oidc.Service, *oidctest.Store, *oidctest.Provider) {
	t.Helper()
	store, provider := oidctest.NewStore(), oidctest.NewProvider()
	accounts := auth.NewService(authtest.NewStore(), &authtest.Mailer{}, authtest.Inline{}, slog.New(slog.DiscardHandler))
	return oidc.NewService(store, provider, accounts, webOrigin), store, provider
}

// stateOf returns the state that address sends to the login page.
func stateOf(t *testing.T, address string) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("state")
}

func TestAuthorizeDrawsADistinctStateAndBindingEachTime(t *testing.T) {
	service, store, _ := newService(t, webOrigin)

	first, firstBinding, err := service.Authorize(t.Context(), oidc.ClientMobile)
	if err != nil {
		t.Fatal(err)
	}
	second, secondBinding, err := service.Authorize(t.Context(), oidc.ClientMobile)
	if err != nil {
		t.Fatal(err)
	}

	if stateOf(t, first) == stateOf(t, second) || firstBinding == secondBinding || len(firstBinding) != 43 {
		t.Fatalf("states %q and %q, bindings %q and %q: want distinct secrets of 43 characters",
			stateOf(t, first), stateOf(t, second), firstBinding, secondBinding)
	}
	if store.Len() != 2 {
		t.Fatalf("%d logins kept, want 2", store.Len())
	}
}

func TestAuthorizeWebWithoutAWebOrigin(t *testing.T) {
	service, store, _ := newService(t, "")

	_, _, err := service.Authorize(t.Context(), oidc.ClientWeb)

	if !errors.Is(err, oidc.ErrWebClientNotConfigured) || store.Len() != 0 {
		t.Fatalf("got %v and %d logins, want ErrWebClientNotConfigured and none", err, store.Len())
	}
}

// A provider down leaves no login behind.
func TestAuthorizeWhileTheProviderIsDown(t *testing.T) {
	service, store, provider := newService(t, webOrigin)
	provider.Err = oidc.ErrUnavailable

	_, _, err := service.Authorize(t.Context(), oidc.ClientMobile)

	if !errors.Is(err, oidc.ErrUnavailable) || store.Len() != 0 {
		t.Fatalf("got %v and %d logins, want ErrUnavailable and none", err, store.Len())
	}
}

func TestLoginExpiresAfterTenMinutes(t *testing.T) {
	service, _, provider := newService(t, webOrigin)
	now := time.Now()
	oidc.SetNow(service, func() time.Time { return now })
	_, binding, err := service.Authorize(t.Context(), oidc.ClientMobile)
	if err != nil {
		t.Fatal(err)
	}
	state := provider.Accept("code-1", oidc.Claims{Subject: "bob-sub", Email: "bob@example.com"})

	now = now.Add(oidc.LoginTTL)

	if _, err := service.Callback(t.Context(), state, "code-1", ""); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("Callback: got %v, want ErrInvalidState", err)
	}
	if _, err := service.Complete(t.Context(), oidc.ClientMobile, state, "code-1", binding, ""); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("Complete: got %v, want ErrInvalidState", err)
	}
}

// An address that registration would refuse cannot make an account: the
// provider gave an identity the login cannot use.
func TestCompleteRefusesAnUnusableAddress(t *testing.T) {
	service, _, provider := newService(t, webOrigin)
	_, binding, err := service.Authorize(t.Context(), oidc.ClientMobile)
	if err != nil {
		t.Fatal(err)
	}
	state := provider.Accept("code-1", oidc.Claims{Subject: "bob-sub", Email: strings.Repeat("b", 250) + "@example.com"})

	_, err = service.Complete(t.Context(), oidc.ClientMobile, state, "code-1", binding, "")

	if !errors.Is(err, oidc.ErrRejected) {
		t.Fatalf("got %v, want ErrRejected", err)
	}
}

// The web origin removed after the login was opened: no client to go back to.
func TestCallbackOfAWebLoginWithoutAWebOrigin(t *testing.T) {
	store, provider := oidctest.NewStore(), oidctest.NewProvider()
	accounts := auth.NewService(authtest.NewStore(), &authtest.Mailer{}, authtest.Inline{}, slog.New(slog.DiscardHandler))
	opener := oidc.NewService(store, provider, accounts, webOrigin)
	if _, _, err := opener.Authorize(t.Context(), oidc.ClientWeb); err != nil {
		t.Fatal(err)
	}
	state := provider.Accept("code-1", oidc.Claims{Subject: "bob-sub", Email: "bob@example.com"})

	_, err := oidc.NewService(store, provider, accounts, "").Callback(t.Context(), state, "code-1", "")

	if !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("got %v, want ErrInvalidState", err)
	}
}
