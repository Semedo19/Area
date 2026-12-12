package config_test

import (
	"strings"
	"testing"

	"area/server/internal/config"
)

// discordCanary is the client secret of the test environment. It must never
// appear in an error.
const discordCanary = "dc-secret-8a2e-do-not-print"

const discordClientID = "1180000000000000009"

func TestLoadConnectorsReadsTheDiscordApp(t *testing.T) {
	got, err := config.LoadConnectors(env(withCallerTokens(map[string]string{
		config.EnvDiscordClientID:     discordClientID,
		config.EnvDiscordClientSecret: discordCanary,
	})))

	if err != nil {
		t.Fatalf("LoadConnectors() error = %v", err)
	}
	if got.Discord.ClientID != discordClientID || got.Discord.ClientSecret.Reveal() != discordCanary {
		t.Fatalf("LoadConnectors().Discord = %+v", got.Discord)
	}
}

// Both are optional: unset, Discord cannot be linked, and the services start.
func TestLoadConnectorsWithoutDiscordApp(t *testing.T) {
	got, err := config.LoadConnectors(env(withCallerTokens(nil)))

	if err != nil {
		t.Fatalf("LoadConnectors() error = %v", err)
	}
	if got.Discord.ClientID != "" || got.Discord.ClientSecret.Reveal() != "" {
		t.Fatalf("LoadConnectors().Discord = %+v, want it unset", got.Discord)
	}
}

// One without the other is a mistake, reported without the secret.
func TestLoadConnectorsDiscordAppHalfSet(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"secret without id", map[string]string{config.EnvDiscordClientSecret: discordCanary}, config.EnvDiscordClientID},
		{"id without secret", map[string]string{config.EnvDiscordClientID: discordClientID}, config.EnvDiscordClientSecret},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.LoadConnectors(env(withCallerTokens(tt.vars)))

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadConnectors() error = %v, want it to name %s", err, tt.want)
			}
			if strings.Contains(err.Error(), discordCanary) {
				t.Fatalf("error %q prints the secret", err)
			}
		})
	}
}
