package config_test

import (
	"strings"
	"testing"

	"area/server/internal/config"
)

// githubCanary is the client secret of the test environment. It must never
// appear in an error.
const githubCanary = "gh-secret-3f9b-do-not-print"

func TestLoadConnectorsReadsTheGitHubApp(t *testing.T) {
	got, err := config.LoadConnectors(env(withCallerTokens(map[string]string{
		"GITHUB_CLIENT_ID":     "Ov23liAbCdEf",
		"GITHUB_CLIENT_SECRET": githubCanary,
	})))

	if err != nil {
		t.Fatalf("LoadConnectors() error = %v", err)
	}
	if got.GitHub.ClientID != "Ov23liAbCdEf" || got.GitHub.ClientSecret.Reveal() != githubCanary {
		t.Fatalf("LoadConnectors().GitHub = %+v", got.GitHub)
	}
	if !got.GitHub.Configured() {
		t.Fatal("Configured() = false, want true")
	}
}

// Both are optional: unset, GitHub cannot be linked, and the services start.
func TestLoadConnectorsWithoutGitHubApp(t *testing.T) {
	got, err := config.LoadConnectors(env(withCallerTokens(map[string]string{"GITHUB_CLIENT_ID": "", "GITHUB_CLIENT_SECRET": ""})))

	if err != nil {
		t.Fatalf("LoadConnectors() error = %v", err)
	}
	if got.GitHub.Configured() {
		t.Fatalf("LoadConnectors().GitHub = %+v, want it not configured", got.GitHub)
	}
}

// One without the other is a mistake, reported without the secret.
func TestLoadConnectorsGitHubAppHalfSet(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"secret without id", map[string]string{"GITHUB_CLIENT_SECRET": githubCanary}, "GITHUB_CLIENT_ID"},
		{"id without secret", map[string]string{"GITHUB_CLIENT_ID": "Ov23liAbCdEf"}, "GITHUB_CLIENT_SECRET"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.LoadConnectors(env(withCallerTokens(tt.vars)))

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadConnectors() error = %v, want it to name %s", err, tt.want)
			}
			if strings.Contains(err.Error(), githubCanary) {
				t.Fatalf("error %q prints the secret", err)
			}
		})
	}
}

// The other services never read the OAuth App: a half-set app does not stop
// them.
func TestLoadIgnoresTheGitHubApp(t *testing.T) {
	if _, err := config.Load(env(withDB(map[string]string{"GITHUB_CLIENT_SECRET": githubCanary}))); err != nil {
		t.Fatalf("Load() error = %v, want the GitHub app ignored", err)
	}
}
