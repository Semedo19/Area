// Package connectors holds the connectors service: the node types of every
// third-party service, and the registry built from them at start-up
// (ADR 0005).
package connectors

import (
	"net/http"

	"area/server/internal/config"
	"area/server/internal/connectors/calendar"
	"area/server/internal/connectors/discord"
	"area/server/internal/connectors/github"
	"area/server/internal/connectors/gmail"
	"area/server/internal/connectors/spotify"
	"area/server/internal/node"
	"area/server/internal/secret"
)

// NewRegistry lists every service and its node types. Adding a node type
// adds it to its service; adding a service adds one line here (ENG-EXT).
func NewRegistry() (*node.Registry, error) {
	return node.NewRegistry(
		calendar.NewService(calendar.APIURL),
		discord.NewService(discord.APIURL),
		github.NewService(github.APIURL),
		gmail.NewService(gmail.APIURL),
		spotify.NewService(spotify.APIURL),
	)
}

// NewProviders lists the services linked through OAuth2 (ADR 0016), by
// catalogue id, with the client of this server there. A service whose client
// is unset stays listed: linking it answers service_not_configured.
func NewProviders(gitHub config.GitHub, discordApp config.Discord, spotifyApp config.Spotify, google config.Google) map[string]OAuth2Provider {
	return map[string]OAuth2Provider{
		"calendar": {
			AuthorizeURL: calendar.AuthorizeURL,
			TokenURL:     calendar.TokenURL,
			Scopes:       []string{calendar.Scope},
			// The client of Gmail, with a consent of its own (ADR 0008).
			PKCE:         true,
			PartialGrant: true,
			ClientID:     google.ClientID,
			ClientSecret: google.ClientSecret,
		},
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
		"gmail": {
			AuthorizeURL: gmail.AuthorizeURL,
			TokenURL:     gmail.TokenURL,
			Scopes:       gmail.Scopes(),
			// Google accepts PKCE, with the S256 method: the OIDC login sends it
			// too (ADR 0029).
			PKCE:         true,
			PartialGrant: true,
			ClientID:     google.ClientID,
			ClientSecret: google.ClientSecret,
		},
		"spotify": {
			AuthorizeURL: spotify.AuthorizeURL,
			TokenURL:     spotify.TokenURL,
			Scopes:       spotify.Scopes(),
			// Spotify asks a client that keeps a secret to send a code
			// challenge too, with the S256 method.
			PKCE:         true,
			ClientID:     spotifyApp.ClientID,
			ClientSecret: spotifyApp.ClientSecret,
		},
	}
}

// Credential turns the active Subscription of a user into what the nodes of
// one service receive (node.Call): client is the bounded client of the
// connectors, which it wraps with the token, the node never reads it
// (ADR 0008). Its error is the classified failure of the node.
type Credential func(client *http.Client, sub Subscription) (node.Call, error)

// NewCredentials lists, by catalogue id, how the nodes of each service linked
// through OAuth2 call it: with the delegated token of the user for GitHub, Gmail,
// Google Calendar and Spotify, with the token of the shared bot and the server of the user for Discord
// (ADR 0019). A service without a Subscription has no entry: its nodes get
// the bare client.
func NewCredentials(discordBot secret.Value) map[string]Credential {
	return map[string]Credential{
		"calendar": func(client *http.Client, sub Subscription) (node.Call, error) {
			if sub.Access.Reveal() == "" {
				// Linking Google Calendar again gives a token.
				return node.Call{}, node.Permanent(node.CodeTokenRejected, "the Google Calendar subscription has no token: link Google Calendar again")
			}
			return node.Call{HTTP: calendar.UserClient(client, calendar.APIURL, sub.Access)}, nil
		},
		"discord": func(client *http.Client, sub Subscription) (node.Call, error) {
			if discordBot.Reveal() == "" {
				// Discord would refuse every call: no need to make one.
				return node.Call{}, node.Permanent(node.CodeForbidden, "this server has no Discord bot")
			}
			return node.Call{HTTP: discord.BotClient(client, discord.APIURL, discordBot), Account: sub.Account}, nil
		},
		"github": func(client *http.Client, sub Subscription) (node.Call, error) {
			if sub.Access.Reveal() == "" {
				// Linking GitHub again gives a token.
				return node.Call{}, node.Permanent(node.CodeTokenRejected, "the GitHub subscription has no token: link GitHub again")
			}
			return node.Call{HTTP: github.UserClient(client, github.APIURL, sub.Access)}, nil
		},
		"gmail": func(client *http.Client, sub Subscription) (node.Call, error) {
			if sub.Access.Reveal() == "" {
				// Linking Gmail again gives a token.
				return node.Call{}, node.Permanent(node.CodeTokenRejected, "the Gmail subscription has no token: link Gmail again")
			}
			return node.Call{HTTP: gmail.UserClient(client, gmail.APIURL, sub.Access)}, nil
		},
		"spotify": func(client *http.Client, sub Subscription) (node.Call, error) {
			if sub.Access.Reveal() == "" {
				// Linking Spotify again gives a token.
				return node.Call{}, node.Permanent(node.CodeTokenRejected, "the Spotify subscription has no token: link Spotify again")
			}
			return node.Call{HTTP: spotify.UserClient(client, spotify.APIURL, sub.Access)}, nil
		},
	}
}
