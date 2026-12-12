package config

import (
	"fmt"

	"area/server/internal/secret"
)

// Environment variables of the GitHub OAuth App (ADR 0019), read by Load.
const (
	EnvGitHubClientID     = "GITHUB_CLIENT_ID"
	EnvGitHubClientSecret = "GITHUB_CLIENT_SECRET" //nolint:gosec // the name of a variable, not a credential
)

// GitHub holds the credentials of the OAuth App through which users link
// GitHub. The connectors service exchanges the code of the link flow with
// the secret (ADR 0005, ADR 0016); which service reads the id, to build the
// consent address, is decided with #39.
type GitHub struct {
	ClientID     string
	ClientSecret secret.Value
}

// Configured reports whether the OAuth App is set: without it, GitHub cannot
// be linked.
func (g GitHub) Configured() bool { return g.ClientID != "" }

// parseGitHub reads the OAuth App. Both variables are optional, so that the
// services start without a GitHub app, but one without the other is refused.
func parseGitHub(lookup LookupFunc) (GitHub, error) {
	id, hasID := read(lookup, EnvGitHubClientID)
	clientSecret, hasSecret := read(lookup, EnvGitHubClientSecret)
	switch {
	case hasID && !hasSecret:
		return GitHub{}, fmt.Errorf("%s is set, so %s must be set too", EnvGitHubClientID, EnvGitHubClientSecret)
	case hasSecret && !hasID:
		return GitHub{}, fmt.Errorf("%s is set, so %s must be set too", EnvGitHubClientSecret, EnvGitHubClientID)
	}
	return GitHub{ClientID: id, ClientSecret: secret.New(clientSecret)}, nil
}
