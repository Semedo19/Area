package main

import (
	"log/slog"

	"area/server/internal/api"
	"area/server/internal/auth"
	"area/server/internal/config"
	"area/server/internal/health"
	"area/server/internal/oidc"
	"area/server/internal/outbound"
)

// oidcLogin returns the OIDC login of cfg and the oidc check of /health
// (ADR 0026, ADR 0029). Without a provider, the login is nil and its
// operations answer 404, and the check has no probe: not_configured, never
// failing the answer. Once configured, the check is required, and reads the
// discovery document at each round.
func oidcLogin(cfg config.API, store oidc.Store, accounts *auth.Service, logger *slog.Logger) (api.OIDCLogin, health.Check) {
	if !cfg.OIDC.Configured() {
		return nil, health.Check{Name: health.OIDC}
	}
	provider := oidc.NewProvider(cfg.OIDC, cfg.PublicURL+oidc.CallbackPath, outbound.New(cfg.Outbound))
	logger.Info("OIDC login enabled", slog.String("issuer", cfg.OIDC.Issuer))
	login := oidc.NewService(store, provider, accounts, cfg.WebOrigin)
	return login, health.Check{Name: health.OIDC, Required: true, Probe: provider.Probe}
}
