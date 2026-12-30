package connectors_test

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/connectors/calendar"
	"area/server/internal/connectors/discord"
	"area/server/internal/connectors/github"
	"area/server/internal/connectors/gmail"
	"area/server/internal/connectors/spotify"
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
	providers := connectors.NewProviders(config.GitHub{}, config.Discord{}, config.Spotify{}, config.Google{})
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

	got := connectors.NewProviders(app, config.Discord{}, config.Spotify{}, config.Google{})["github"]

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

// The link of Discord adds the bot, on a server, with the three permissions
// of ADR 0019: View Channels, Send Messages, Read Message History.
func TestNewProvidersDiscord(t *testing.T) {
	app := config.Discord{ClientID: "1180000000000000009", ClientSecret: secret.New("the-secret")}

	got := connectors.NewProviders(config.GitHub{}, app, config.Spotify{}, config.Google{})["discord"]

	if got.AuthorizeURL != discord.AuthorizeURL || got.TokenURL != discord.TokenURL || !got.AddsBot {
		t.Fatalf("NewProviders()[discord] = %+v, want the endpoints of Discord, adding the bot", got)
	}
	if !slices.Equal(got.Scopes, []string{"bot"}) {
		t.Fatalf("Scopes = %v, want only bot (ADR 0019)", got.Scopes)
	}
	address, err := url.Parse(got.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	if query := address.Query(); query.Get("permissions") != "68608" || query.Get("integration_type") != "0" {
		t.Fatalf("consent page %s, want permissions 68608 (1024 + 2048 + 65536) on a server", got.AuthorizeURL)
	}
	if got.ClientID != app.ClientID || got.ClientSecret.Reveal() != "the-secret" {
		t.Fatalf("the client of Discord is not the configured application: %+v", got)
	}
}

// The link of Spotify asks for the saved tracks and the playlists, nothing
// more, with PKCE, which Spotify asks of a client that keeps a secret.
func TestNewProvidersSpotify(t *testing.T) {
	app := config.Spotify{ClientID: "0123456789abcdef0123456789abcdef", ClientSecret: secret.New("the-secret")}

	got := connectors.NewProviders(config.GitHub{}, config.Discord{}, app, config.Google{})["spotify"]

	if got.AuthorizeURL != spotify.AuthorizeURL || got.TokenURL != spotify.TokenURL || !got.PKCE || got.AddsBot {
		t.Fatalf("NewProviders()[spotify] = %+v, want the endpoints of Spotify with PKCE", got)
	}
	if want := []string{"user-library-read", "playlist-modify-public", "playlist-modify-private"}; !slices.Equal(got.Scopes, want) {
		t.Fatalf("Scopes = %v, want %v", got.Scopes, want)
	}
	if got.ClientID != app.ClientID || got.ClientSecret.Reveal() != "the-secret" {
		t.Fatalf("the client of Spotify is not the configured app: %+v", got)
	}
}

// The link of Gmail asks to read the mails and to send one, nothing more, and
// for a refresh token at each link. The user may grant only one of the two.
func TestNewProvidersGmail(t *testing.T) {
	app := config.Google{ClientID: "1234-abc.apps.googleusercontent.com", ClientSecret: secret.New("the-secret")}

	got := connectors.NewProviders(config.GitHub{}, config.Discord{}, config.Spotify{}, app)["gmail"]

	if got.AuthorizeURL != gmail.AuthorizeURL || got.TokenURL != gmail.TokenURL || !got.PKCE || got.AddsBot {
		t.Fatalf("NewProviders()[gmail] = %+v, want the endpoints of Google with PKCE", got)
	}
	if want := []string{"https://www.googleapis.com/auth/gmail.readonly", "https://www.googleapis.com/auth/gmail.send"}; !slices.Equal(got.Scopes, want) || !got.PartialGrant {
		t.Fatalf("Scopes = %v, PartialGrant = %t, want %v and true", got.Scopes, got.PartialGrant, want)
	}
	address, err := url.Parse(got.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	if query := address.Query(); query.Get("access_type") != "offline" || query.Get("prompt") != "consent" {
		t.Fatalf("consent page %s, want a refresh token at each link", got.AuthorizeURL)
	}
	if got.ClientID != app.ClientID || got.ClientSecret.Reveal() != "the-secret" {
		t.Fatalf("the client of Gmail is not the configured one: %+v", got)
	}
}

// The link of Google Calendar has its own consent (ADR 0008), with the client
// of Gmail: it asks for the events of the calendars the user owns, nothing
// more, and for a refresh token at each link.
func TestNewProvidersCalendar(t *testing.T) {
	app := config.Google{ClientID: "1234-abc.apps.googleusercontent.com", ClientSecret: secret.New("the-secret")}

	got := connectors.NewProviders(config.GitHub{}, config.Discord{}, config.Spotify{}, app)["calendar"]

	if got.AuthorizeURL != calendar.AuthorizeURL || got.TokenURL != calendar.TokenURL || !got.PKCE || got.AddsBot {
		t.Fatalf("NewProviders()[calendar] = %+v, want the endpoints of Google with PKCE", got)
	}
	if want := []string{"https://www.googleapis.com/auth/calendar.events.owned"}; !slices.Equal(got.Scopes, want) || !got.PartialGrant {
		t.Fatalf("Scopes = %v, PartialGrant = %t, want %v and true", got.Scopes, got.PartialGrant, want)
	}
	address, err := url.Parse(got.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	if query := address.Query(); query.Get("access_type") != "offline" || query.Get("prompt") != "consent" {
		t.Fatalf("consent page %s, want a refresh token at each link", got.AuthorizeURL)
	}
	if got.ClientID != app.ClientID || got.ClientSecret.Reveal() != "the-secret" {
		t.Fatalf("the client of Google Calendar is not the configured one: %+v", got)
	}
}

// Every service of the catalogue linked through OAuth2 gives its nodes the
// token of its Subscription, and no other service has credentials: without
// them, its nodes would call it without any token.
func TestNewCredentialsMatchTheCatalogue(t *testing.T) {
	registry, err := connectors.NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	credentials := connectors.NewCredentials(secret.New("bot"))
	for _, service := range registry.Catalog() {
		_, ok := credentials[service.Spec.ID]
		if oauth2 := service.Spec.Subscription == node.SubscriptionOAuth2; ok != oauth2 {
			t.Errorf("service %s: credentials %t, linked through OAuth2 %t", service.Spec.ID, ok, oauth2)
		}
	}
	for id := range credentials {
		if !slices.ContainsFunc(registry.Catalog(), func(s node.ServiceCatalog) bool { return s.Spec.ID == id }) {
			t.Errorf("credentials %s: not a service of the catalogue", id)
		}
	}
}

func TestNewCredentialsGitHub(t *testing.T) {
	credential := connectors.NewCredentials(secret.Value{})["github"]

	call, err := credential(&http.Client{}, connectors.Subscription{State: "active", Access: secret.New("user-token")})
	if err != nil || call.HTTP == nil || call.Account != "" {
		t.Fatalf("got %+v, %v; want a client and no account", call, err)
	}
	// Linked without a token: only linking again can fix it.
	_, err = credential(&http.Client{}, connectors.Subscription{State: "active"})
	if failure := (*node.Error)(nil); !errors.As(err, &failure) || failure.Code != node.CodeTokenRejected {
		t.Fatalf("without a token: %v, want token_rejected", err)
	}
}

func TestNewCredentialsDiscord(t *testing.T) {
	sub := connectors.Subscription{State: "active", Account: "1572660253781262407"}

	call, err := connectors.NewCredentials(secret.New("bot"))["discord"](&http.Client{}, sub)
	if err != nil || call.HTTP == nil || call.Account != sub.Account {
		t.Fatalf("got %+v, %v; want the bot client and the server of the Subscription", call, err)
	}
	// Without the token of the bot, Discord would refuse every call.
	_, err = connectors.NewCredentials(secret.Value{})["discord"](&http.Client{}, sub)
	if failure := (*node.Error)(nil); !errors.As(err, &failure) || failure.Code != node.CodeForbidden {
		t.Fatalf("without a bot: %v, want forbidden", err)
	}
}

func TestNewCredentialsSpotify(t *testing.T) {
	credential := connectors.NewCredentials(secret.Value{})["spotify"]

	call, err := credential(&http.Client{}, connectors.Subscription{State: "active", Access: secret.New("user-token")})
	if err != nil || call.HTTP == nil || call.Account != "" {
		t.Fatalf("got %+v, %v; want a client and no account", call, err)
	}
	// Linked without a token: only linking again can fix it.
	_, err = credential(&http.Client{}, connectors.Subscription{State: "active"})
	if failure := (*node.Error)(nil); !errors.As(err, &failure) || failure.Code != node.CodeTokenRejected {
		t.Fatalf("without a token: %v, want token_rejected", err)
	}
}

func TestNewCredentialsGmail(t *testing.T) {
	credential := connectors.NewCredentials(secret.Value{})["gmail"]

	call, err := credential(&http.Client{}, connectors.Subscription{State: "active", Access: secret.New("user-token")})
	if err != nil || call.HTTP == nil || call.Account != "" {
		t.Fatalf("got %+v, %v; want a client and no account", call, err)
	}
	// Linked without a token: only linking again can fix it.
	_, err = credential(&http.Client{}, connectors.Subscription{State: "active"})
	if failure := (*node.Error)(nil); !errors.As(err, &failure) || failure.Code != node.CodeTokenRejected {
		t.Fatalf("without a token: %v, want token_rejected", err)
	}
}

func TestNewCredentialsCalendar(t *testing.T) {
	credential := connectors.NewCredentials(secret.Value{})["calendar"]

	call, err := credential(&http.Client{}, connectors.Subscription{State: "active", Access: secret.New("user-token")})
	if err != nil || call.HTTP == nil || call.Account != "" {
		t.Fatalf("got %+v, %v; want a client and no account", call, err)
	}
	// Linked without a token: only linking again can fix it.
	_, err = credential(&http.Client{}, connectors.Subscription{State: "active"})
	if failure := (*node.Error)(nil); !errors.As(err, &failure) || failure.Code != node.CodeTokenRejected {
		t.Fatalf("without a token: %v, want token_rejected", err)
	}
}
