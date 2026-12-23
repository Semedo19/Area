package main

import (
	"log/slog"
	"testing"

	"area/server/internal/auth"
	"area/server/internal/auth/authtest"
	"area/server/internal/config"
	"area/server/internal/health"
	"area/server/internal/oidc/oidctest"
	"area/server/internal/secret"
)

// Without a provider, no login, and the oidc check of /health stays
// not_configured: no probe, not required (ADR 0026).
func TestOIDCLoginWithoutAProvider(t *testing.T) {
	login, check := oidcLogin(config.API{}, oidctest.NewStore(), nil, slog.New(slog.DiscardHandler))

	if login != nil {
		t.Fatalf("login = %v, want none", login)
	}
	if check.Name != health.OIDC || check.Required || check.Probe != nil {
		t.Fatalf("check = %+v, want oidc without probe, not required", check)
	}
}

// With a provider, the check is required and probes it.
func TestOIDCLoginWithAProvider(t *testing.T) {
	cfg := config.API{PublicURL: "http://localhost:8080", OIDC: config.OIDC{
		Issuer: "https://accounts.google.com", ClientID: "client", ClientSecret: secret.New("secret"),
	}}
	accounts := auth.NewService(authtest.NewStore(), &authtest.Mailer{}, authtest.Inline{}, slog.New(slog.DiscardHandler))

	login, check := oidcLogin(cfg, oidctest.NewStore(), accounts, slog.New(slog.DiscardHandler))

	if login == nil {
		t.Fatal("login = nil, want the OIDC login")
	}
	if check.Name != health.OIDC || !check.Required || check.Probe == nil {
		t.Fatalf("check = %+v, want oidc with a probe, required", check)
	}
}
