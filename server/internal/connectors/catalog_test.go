package connectors_test

import (
	"slices"
	"testing"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/connectors/github"
	"area/server/internal/node"
	"area/server/internal/secret"
)

// TestNewRegistry fails the CI on a badly declared node type, before the
// connectors service refuses to start with it.
func TestNewRegistry(t *testing.T) {
	if _, err := connectors.NewRegistry(); err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
}

// Every service of the catalogue linked through OAuth2 has a provider, and
// every provider is such a service: otherwise linking it would answer
// unknown_service.
func TestNewProvidersMatchTheCatalogue(t *testing.T) {
	registry, err := connectors.NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	var oauth2 []string
	for _, service := range registry.Catalog() {
		if service.Spec.Subscription == node.SubscriptionOAuth2 {
			oauth2 = append(oauth2, service.Spec.ID)
		}
	}
	providers := connectors.NewProviders(config.GitHub{})
	for _, id := range oauth2 {
		if _, ok := providers[id]; !ok {
			t.Errorf("service %s is linked through OAuth2, but has no provider", id)
		}
	}
	for id := range providers {
		if !slices.Contains(oauth2, id) {
			t.Errorf("provider %s is not a service of the catalogue linked through OAuth2", id)
		}
	}
}

func TestNewProvidersGitHub(t *testing.T) {
	app := config.GitHub{ClientID: "Ov23liAbCdEf", ClientSecret: secret.New("the-secret")}

	got := connectors.NewProviders(app)["github"]

	if got.AuthorizeURL != github.AuthorizeURL || got.TokenURL != github.TokenURL || !got.PKCE {
		t.Fatalf("NewProviders()[github] = %+v, want the endpoints of GitHub with PKCE", got)
	}
	if !slices.Equal(got.Scopes, []string{"public_repo"}) {
		t.Fatalf("Scopes = %v, want only public_repo (ADR 0019)", got.Scopes)
	}
	if got.ClientID != app.ClientID || got.ClientSecret.Reveal() != "the-secret" {
		t.Fatalf("the client of GitHub is not the configured OAuth App: %+v", got)
	}
}
