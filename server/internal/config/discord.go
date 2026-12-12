package config

import (
	"fmt"

	"area/server/internal/secret"
)

// Environment variables of the Discord application (ADR 0019), read by
// LoadConnectors only.
const (
	EnvDiscordClientID     = "DISCORD_CLIENT_ID"
	EnvDiscordClientSecret = "DISCORD_CLIENT_SECRET"
)

// Discord holds the OAuth2 credentials of the Discord application, through
// which users add its bot to their server. Only the connectors service reads
// them: it builds the consent address with the id, then exchanges the code
// of the link with the secret (ADR 0005, ADR 0016). The bot's own token is
// apart (Connectors.DiscordBotToken).
type Discord struct {
	ClientID     string
	ClientSecret secret.Value
}

// parseDiscord reads the application. Both variables are optional, so that
// the services start without Discord, but one without the other is refused.
func parseDiscord(lookup LookupFunc) (Discord, error) {
	id, hasID := read(lookup, EnvDiscordClientID)
	clientSecret, hasSecret := read(lookup, EnvDiscordClientSecret)
	switch {
	case hasID && !hasSecret:
		return Discord{}, fmt.Errorf("%s is set, so %s must be set too", EnvDiscordClientID, EnvDiscordClientSecret)
	case hasSecret && !hasID:
		return Discord{}, fmt.Errorf("%s is set, so %s must be set too", EnvDiscordClientSecret, EnvDiscordClientID)
	}
	return Discord{ClientID: id, ClientSecret: secret.New(clientSecret)}, nil
}
