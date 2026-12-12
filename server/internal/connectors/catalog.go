// Package connectors holds the connectors service: the node types of every
// third-party service, and the registry built from them at start-up
// (ADR 0005).
package connectors

import (
	"area/server/internal/config"
	"area/server/internal/connectors/discord"
	"area/server/internal/connectors/github"
	"area/server/internal/node"
)

// NewRegistry lists every service and its node types. Adding a node type
// adds it to its service; adding a service adds one line here (ENG-EXT).
func NewRegistry() (*node.Registry, error) {
	return node.NewRegistry(
		discord.NewService(discord.APIURL),
		github.NewService(github.APIURL),
	)
}

// NewProviders lists the services linked through OAuth2 (ADR 0016), by
// catalogue id, with the client of this server there. A service whose client
// is unset stays listed: linking it answers service_not_configured.
func NewProviders(gitHub config.GitHub, discordApp config.Discord) map[string]OAuth2Provider {
	return map[string]OAuth2Provider{
		"discord": {
			AuthorizeURL: discord.AuthorizeURL,
			TokenURL:     discord.TokenURL,
			Scopes:       []string{discord.Scope},
			// The state, bound to the session of the user, protects the link.
			// Discord names an S256 code_verifier only for a client without a
			// secret, at the exchange, and documents no code_challenge for its
			// consent page: this server, which holds a secret, sends neither.
			PKCE:         false,
			AddsBot:      true,
			ClientID:     discordApp.ClientID,
			ClientSecret: discordApp.ClientSecret,
		},
		"github": {
			AuthorizeURL: github.AuthorizeURL,
			TokenURL:     github.TokenURL,
			Scopes:       []string{github.Scope},
			// GitHub accepts PKCE, with the S256 method only.
			PKCE:         true,
			ClientID:     gitHub.ClientID,
			ClientSecret: gitHub.ClientSecret,
		},
	}
}
