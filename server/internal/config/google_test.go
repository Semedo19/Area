package config_test

import (
	"strings"
	"testing"

	"area/server/internal/config"
)

// googleCanary is the client secret of the test environment. It must never
// appear in an error.
const googleCanary = "go-secret-5b2d-do-not-print"

func TestLoadConnectorsReadsTheGoogleClient(t *testing.T) {
	got, err := config.LoadConnectors(env(withCallerTokens(map[string]string{
		"GOOGLE_CLIENT_ID":     "1234-abc.apps.googleusercontent.com",
		"GOOGLE_CLIENT_SECRET": googleCanary,
	})))

	if err != nil {
		t.Fatalf("LoadConnectors() error = %v", err)
	}
	if got.Google.ClientID != "1234-abc.apps.googleusercontent.com" || got.Google.ClientSecret.Reveal() != googleCanary {
		t.Fatalf("LoadConnectors().Google = %+v", got.Google)
	}
}

// Both are optional: unset, Gmail and Google Calendar cannot be linked, and the services start.
func TestLoadConnectorsWithoutGoogleClient(t *testing.T) {
	got, err := config.LoadConnectors(env(withCallerTokens(map[string]string{})))

	if err != nil {
		t.Fatalf("LoadConnectors() error = %v", err)
	}
	if got.Google.ClientID != "" || got.Google.ClientSecret.Reveal() != "" {
		t.Fatalf("LoadConnectors().Google = %+v, want it empty", got.Google)
	}
}

// One without the other is a mistake, reported without the secret.
func TestLoadConnectorsGoogleClientHalfSet(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"secret without id", map[string]string{"GOOGLE_CLIENT_SECRET": googleCanary}, "GOOGLE_CLIENT_ID"},
		{"id without secret", map[string]string{"GOOGLE_CLIENT_ID": "1234-abc.apps.googleusercontent.com"}, "GOOGLE_CLIENT_SECRET"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.LoadConnectors(env(withCallerTokens(tt.vars)))

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadConnectors() error = %v, want it to name %s", err, tt.want)
			}
			if strings.Contains(err.Error(), googleCanary) {
				t.Fatalf("error %q prints the secret", err)
			}
		})
	}
}

// The other services never read the Google client: a half-set client does not
// stop them.
func TestLoadIgnoresTheGoogleClient(t *testing.T) {
	if _, err := config.Load(env(withDB(map[string]string{"GOOGLE_CLIENT_SECRET": googleCanary}))); err != nil {
		t.Fatalf("Load() error = %v, want the Google client ignored", err)
	}
}
