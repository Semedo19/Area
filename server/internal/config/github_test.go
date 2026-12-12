package config_test

import (
	"strings"
	"testing"

	"area/server/internal/config"
)

// githubCanary is the client secret of the test environment. It must never
// appear in an error.
const githubCanary = "gh-secret-3f9b-do-not-print"

func TestLoadGitHubApp(t *testing.T) {
	got, err := config.Load(env(withDB(map[string]string{
		"GITHUB_CLIENT_ID":     "Ov23liAbCdEf",
		"GITHUB_CLIENT_SECRET": githubCanary,
	})))

	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.GitHub.ClientID != "Ov23liAbCdEf" || got.GitHub.ClientSecret.Reveal() != githubCanary {
		t.Fatalf("Load().GitHub = %+v", got.GitHub)
	}
	if !got.GitHub.Configured() {
		t.Fatal("Configured() = false, want true")
	}
}

// Both are optional: unset, GitHub cannot be linked, and the services start.
func TestLoadWithoutGitHubApp(t *testing.T) {
	got, err := config.Load(env(withDB(map[string]string{"GITHUB_CLIENT_ID": "", "GITHUB_CLIENT_SECRET": ""})))

	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.GitHub.Configured() {
		t.Fatalf("Load().GitHub = %+v, want it not configured", got.GitHub)
	}
}

// One without the other is a mistake, reported without the secret.
func TestLoadGitHubAppHalfSet(t *testing.T) {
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
			_, err := config.Load(env(withDB(tt.vars)))

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Load() error = %v, want it to name %s", err, tt.want)
			}
			if strings.Contains(err.Error(), githubCanary) {
				t.Fatalf("error %q prints the secret", err)
			}
		})
	}
}
