package config_test

import (
	"strings"
	"testing"

	"area/server/internal/config"
)

// spotifyCanary is the client secret of the test environment. It must never
// appear in an error.
const spotifyCanary = "sp-secret-7c1e-do-not-print"

func TestLoadConnectorsReadsTheSpotifyApp(t *testing.T) {
	got, err := config.LoadConnectors(env(withCallerTokens(map[string]string{
		"SPOTIFY_CLIENT_ID":     "0123456789abcdef0123456789abcdef",
		"SPOTIFY_CLIENT_SECRET": spotifyCanary,
	})))

	if err != nil {
		t.Fatalf("LoadConnectors() error = %v", err)
	}
	if got.Spotify.ClientID != "0123456789abcdef0123456789abcdef" || got.Spotify.ClientSecret.Reveal() != spotifyCanary {
		t.Fatalf("LoadConnectors().Spotify = %+v", got.Spotify)
	}
}

// Both are optional: unset, Spotify cannot be linked, and the services start.
func TestLoadConnectorsWithoutSpotifyApp(t *testing.T) {
	got, err := config.LoadConnectors(env(withCallerTokens(map[string]string{})))

	if err != nil {
		t.Fatalf("LoadConnectors() error = %v", err)
	}
	if got.Spotify.ClientID != "" || got.Spotify.ClientSecret.Reveal() != "" {
		t.Fatalf("LoadConnectors().Spotify = %+v, want it empty", got.Spotify)
	}
}

// One without the other is a mistake, reported without the secret.
func TestLoadConnectorsSpotifyAppHalfSet(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"secret without id", map[string]string{"SPOTIFY_CLIENT_SECRET": spotifyCanary}, "SPOTIFY_CLIENT_ID"},
		{"id without secret", map[string]string{"SPOTIFY_CLIENT_ID": "0123456789abcdef0123456789abcdef"}, "SPOTIFY_CLIENT_SECRET"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.LoadConnectors(env(withCallerTokens(tt.vars)))

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadConnectors() error = %v, want it to name %s", err, tt.want)
			}
			if strings.Contains(err.Error(), spotifyCanary) {
				t.Fatalf("error %q prints the secret", err)
			}
		})
	}
}

// The other services never read the Spotify app: a half-set app does not
// stop them.
func TestLoadIgnoresTheSpotifyApp(t *testing.T) {
	if _, err := config.Load(env(withDB(map[string]string{"SPOTIFY_CLIENT_SECRET": spotifyCanary}))); err != nil {
		t.Fatalf("Load() error = %v, want the Spotify app ignored", err)
	}
}
