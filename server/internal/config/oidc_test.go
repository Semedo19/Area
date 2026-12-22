package config_test

import (
	"strings"
	"testing"

	"area/server/internal/config"
)

// oidcCanary is the OIDC client secret of the test environment. It must never
// appear in an error.
const oidcCanary = "oidc-secret-7c1e-do-not-print"

func TestLoadAPIReadsTheOIDCClient(t *testing.T) {
	got, err := config.LoadAPI(env(withConnectorsClient(map[string]string{
		"OIDC_ISSUER":        "https://accounts.google.com",
		"OIDC_CLIENT_ID":     "123-abc.apps.googleusercontent.com",
		"OIDC_CLIENT_SECRET": oidcCanary,
	})))

	if err != nil {
		t.Fatalf("LoadAPI() error = %v", err)
	}
	o := got.OIDC
	if o.Issuer != "https://accounts.google.com" || o.ClientID != "123-abc.apps.googleusercontent.com" ||
		o.ClientSecret.Reveal() != oidcCanary || !o.Configured() {
		t.Fatalf("LoadAPI().OIDC = %+v, want the three values, configured", o)
	}
}

// The three are optional together: unset or empty, the API starts without the
// OIDC login.
func TestLoadAPIWithoutOIDCClient(t *testing.T) {
	got, err := config.LoadAPI(env(withConnectorsClient(map[string]string{
		"OIDC_ISSUER": "", "OIDC_CLIENT_ID": "", "OIDC_CLIENT_SECRET": "",
	})))

	if err != nil {
		t.Fatalf("LoadAPI() error = %v", err)
	}
	if got.OIDC.Configured() {
		t.Fatalf("LoadAPI().OIDC = %+v, want it not configured", got.OIDC)
	}
}

// One or two of the three, or an issuer that is not an https address, is a
// mistake, reported without the secret.
func TestLoadAPIRefusesAnIncompleteOIDCClient(t *testing.T) {
	const issuer, id = "https://accounts.google.com", "123-abc.apps.googleusercontent.com"
	tests := []struct {
		name string
		vars map[string]string
		want []string
	}{
		{"secret alone", map[string]string{"OIDC_CLIENT_SECRET": oidcCanary}, []string{"OIDC_ISSUER", "OIDC_CLIENT_ID"}},
		{"issuer and id", map[string]string{"OIDC_ISSUER": issuer, "OIDC_CLIENT_ID": id}, []string{"OIDC_CLIENT_SECRET"}},
		{"issuer alone", map[string]string{"OIDC_ISSUER": issuer}, []string{"OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET"}},
		{"http issuer", map[string]string{
			"OIDC_ISSUER": "http://accounts.google.com", "OIDC_CLIENT_ID": id, "OIDC_CLIENT_SECRET": oidcCanary,
		}, []string{"OIDC_ISSUER", "https"}},
		{"issuer with a query", map[string]string{
			"OIDC_ISSUER": issuer + "?tenant=1", "OIDC_CLIENT_ID": id, "OIDC_CLIENT_SECRET": oidcCanary,
		}, []string{"OIDC_ISSUER"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.LoadAPI(env(withConnectorsClient(tt.vars)))

			if err == nil {
				t.Fatal("LoadAPI() error = nil, want one")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("LoadAPI() error = %v, want it to name %s", err, want)
				}
			}
			if strings.Contains(err.Error(), oidcCanary) {
				t.Fatalf("LoadAPI() error holds the client secret: %v", err)
			}
		})
	}
}

// Only the API reads the OIDC client.
func TestLoadIgnoresTheOIDCClient(t *testing.T) {
	if _, err := config.Load(env(withDB(map[string]string{"OIDC_CLIENT_SECRET": oidcCanary}))); err != nil {
		t.Fatalf("Load() error = %v, want the OIDC_* variables ignored", err)
	}
}
