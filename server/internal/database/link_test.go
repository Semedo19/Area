package database

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/connectorsclient"
	"area/server/internal/outbound"
	"area/server/internal/secret"
	"area/server/internal/subscriptions"
	"area/server/internal/tokencrypt"
)

// These tests run the link flow of #39 (ADR 0016) on the real tables, with
// the roles of each service: the API keeps the states, the connectors write
// the subscription and its tokens.

func TestConnectorsStoreRecordsAndReconnectsASubscription(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := connectors.NewPostgresStore(rolePool(t, ctx, migrator, migratorConfig, envConnectorsURL, "area_connectors"), testCipher(t, 1))
	owner := uuid.MustParse(ownerID)
	expiresAt := time.Now().Add(time.Hour).Truncate(time.Microsecond)

	state, err := store.Link(ctx, owner, "github", connectors.Tokens{Access: "at-1", Refresh: "rt-1", ExpiresAt: expiresAt})
	if err != nil || state != "active" {
		t.Fatalf("first Link() = %q, %v, want active", state, err)
	}
	var access, refresh []byte
	var gotExpiry *time.Time
	var reconnectedAt *time.Time
	read := `SELECT access_token, refresh_token, access_token_expires_at, reconnected_at FROM subscription
		WHERE user_id = $1 AND service = 'github'`
	if err := migrator.QueryRow(ctx, read, owner).Scan(&access, &refresh, &gotExpiry, &reconnectedAt); err != nil {
		t.Fatal(err)
	}
	if opened(t, access, owner, "github", tokencrypt.AccessToken) != "at-1" ||
		opened(t, refresh, owner, "github", tokencrypt.RefreshToken) != "rt-1" ||
		gotExpiry == nil || !gotExpiry.Equal(expiresAt) || reconnectedAt != nil {
		t.Fatalf("stored %v, reconnected %v; want both tokens, the expiry and no reconnection", gotExpiry, reconnectedAt)
	}

	// Linked again while active: new tokens, still no reconnection.
	if _, err := store.Link(ctx, owner, "github", connectors.Tokens{Access: "at-2"}); err != nil {
		t.Fatal(err)
	}
	if err := migrator.QueryRow(ctx, read, owner).Scan(&access, &refresh, &gotExpiry, &reconnectedAt); err != nil {
		t.Fatal(err)
	}
	if opened(t, access, owner, "github", tokencrypt.AccessToken) != "at-2" || refresh != nil || gotExpiry != nil || reconnectedAt != nil {
		t.Fatalf("stored a refresh token %t, %v, reconnected %v; want the new token alone, and no reconnection",
			refresh != nil, gotExpiry, reconnectedAt)
	}

	// Linked again while to reconnect: active, and reconnected_at notes it.
	if _, err := migrator.Exec(ctx, "UPDATE subscription SET state = 'needs_reconnect'"); err != nil {
		t.Fatal(err)
	}
	if state, err := store.Link(ctx, owner, "github", connectors.Tokens{Access: "at-3"}); err != nil || state != "active" {
		t.Fatalf("Link after a pause = %q, %v, want active", state, err)
	}
	if err := migrator.QueryRow(ctx, read, owner).Scan(&access, &refresh, &gotExpiry, &reconnectedAt); err != nil {
		t.Fatal(err)
	}
	if reconnectedAt == nil || time.Since(*reconnectedAt) > time.Minute {
		t.Fatalf("reconnected_at = %v, want now", reconnectedAt)
	}
}

// The link of Discord records the server alone, and linking again replaces
// it (ADR 0019).
func TestConnectorsStoreRecordsTheServerOfTheBot(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := connectors.NewPostgresStore(rolePool(t, ctx, migrator, migratorConfig, envConnectorsURL, "area_connectors"), testCipher(t, 1))
	owner := uuid.MustParse(ownerID)
	read := `SELECT access_token, refresh_token, account FROM subscription WHERE user_id = $1 AND service = 'discord'`

	for _, server := range []string{"1572660253781262407", "1180000000000000009"} {
		if _, err := store.Link(ctx, owner, "discord", connectors.Tokens{Account: server}); err != nil {
			t.Fatalf("Link(%s): %v", server, err)
		}
		var access, refresh []byte
		var account *string
		if err := migrator.QueryRow(ctx, read, owner).Scan(&access, &refresh, &account); err != nil {
			t.Fatal(err)
		}
		if access != nil || refresh != nil || account == nil || *account != server {
			t.Fatalf("stored %q, %q, %v; want no token and the server %s", access, refresh, account, server)
		}
	}
}

// Find gives each node the subscription of its own user to its own service,
// never one of another user or of another service (#214).
func TestConnectorsStoreFindsTheSubscriptionOfOneUserToOneService(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := connectors.NewPostgresStore(rolePool(t, ctx, migrator, migratorConfig, envConnectorsURL, "area_connectors"), testCipher(t, 1))
	owner := uuid.MustParse(ownerID)
	other := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	if _, err := migrator.Exec(ctx, "INSERT INTO user_account (id, email) VALUES ($1, 'other@example.com')", other); err != nil {
		t.Fatal(err)
	}

	links := []struct {
		user    uuid.UUID
		service string
		tokens  connectors.Tokens
	}{
		{owner, "github", connectors.Tokens{Access: "owner-github"}},
		{owner, "discord", connectors.Tokens{Account: "1572660253781262407"}},
		{other, "github", connectors.Tokens{Access: "other-github"}},
	}
	for _, l := range links {
		if _, err := store.Link(ctx, l.user, l.service, l.tokens); err != nil {
			t.Fatalf("Link(%s, %s): %v", l.user, l.service, err)
		}
	}

	for _, l := range links {
		sub, err := store.Find(ctx, l.user, l.service)
		if err != nil {
			t.Fatalf("Find(%s, %s): %v", l.user, l.service, err)
		}
		if sub.State != "active" || sub.Access.Reveal() != l.tokens.Access || sub.Account != l.tokens.Account {
			t.Fatalf("Find(%s, %s) = %q, token %q, account %q; want active, %q, %q", l.user, l.service,
				sub.State, sub.Access.Reveal(), sub.Account, l.tokens.Access, l.tokens.Account)
		}
	}

	// The other user never linked Discord.
	if _, err := store.Find(ctx, other, "discord"); !errors.Is(err, connectors.ErrNotLinked) {
		t.Fatalf("Find of a service never linked: %v, want ErrNotLinked", err)
	}
}

// A refused token pauses its subscription, once, but not one linked again
// since it was read (ADR 0008, ADR 0013).
func TestConnectorsStorePausesTheSubscriptionWhoseTokenWasRefused(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := connectors.NewPostgresStore(rolePool(t, ctx, migrator, migratorConfig, envConnectorsURL, "area_connectors"), testCipher(t, 1))
	owner := uuid.MustParse(ownerID)
	state := func(service string) string {
		t.Helper()
		var s string
		if err := migrator.QueryRow(ctx, "SELECT state FROM subscription WHERE user_id = $1 AND service = $2",
			owner, service).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	for _, l := range []struct {
		service string
		tokens  connectors.Tokens
	}{
		{"github", connectors.Tokens{Access: "refused"}},
		{"discord", connectors.Tokens{Account: "1572660253781262407"}},
	} {
		if _, err := store.Link(ctx, owner, l.service, l.tokens); err != nil {
			t.Fatal(err)
		}
		seen, err := store.Find(ctx, owner, l.service)
		if err != nil {
			t.Fatal(err)
		}
		if paused, err := store.NeedsReconnect(ctx, owner, l.service, seen); err != nil || !paused {
			t.Fatalf("%s: NeedsReconnect = %t, %v; want true", l.service, paused, err)
		}
		if got := state(l.service); got != "needs_reconnect" {
			t.Fatalf("%s: state %q after a refused token, want needs_reconnect", l.service, got)
		}
	}

	// Linked again during the call, with a new token or with the same
	// Discord server: the refusal seen before pauses nothing.
	for _, l := range []struct {
		service string
		tokens  connectors.Tokens
	}{
		{"github", connectors.Tokens{Access: "new"}},
		{"discord", connectors.Tokens{Account: "1572660253781262407"}},
	} {
		if _, err := store.Link(ctx, owner, l.service, l.tokens); err != nil {
			t.Fatal(err)
		}
		seen, err := store.Find(ctx, owner, l.service)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.Link(ctx, owner, l.service, l.tokens); err != nil {
			t.Fatal(err)
		}
		if paused, err := store.NeedsReconnect(ctx, owner, l.service, seen); err != nil || paused {
			t.Fatalf("%s: NeedsReconnect = %t, %v after a new link; want false", l.service, paused, err)
		}
		if got := state(l.service); got != "active" {
			t.Fatalf("%s: state %q after the refusal of a link replaced since, want active", l.service, got)
		}
	}

	// Two runs refused with the same Subscription: only the first pauses it.
	seen, err := store.Find(ctx, owner, "github")
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false} {
		if paused, err := store.NeedsReconnect(ctx, owner, "github", seen); err != nil || paused != want {
			t.Fatalf("refusal %d: NeedsReconnect = %t, %v; want %t", i+1, paused, err, want)
		}
	}
}

// TestLinkFlowFromConsentToSubscription runs the whole link: the API opens
// the flow and keeps the state, the browser comes back, the API ends the flow
// with the session of the user, and the connectors exchange the code with a
// fake provider and record the subscription. A replayed state is refused.
func TestLinkFlowFromConsentToSubscription(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	apiPool := rolePool(t, ctx, migrator, migratorConfig, envAPIURL, "area_api")
	connectorsPool := rolePool(t, ctx, migrator, migratorConfig, envConnectorsURL, "area_connectors")
	owner := uuid.MustParse(ownerID)

	// The provider accepts the code only with the verifier of the challenge
	// it was shown.
	var challenge string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if s256(r.PostForm.Get("code_verifier")) != challenge || r.PostForm.Get("code") != "the-code" {
			_, _ = io.WriteString(w, `{"error":"bad_verification_code"}`)
			return
		}
		_, _ = io.WriteString(w, `{"access_token":"user-token","token_type":"bearer"}`)
	}))
	t.Cleanup(provider.Close)

	const apiToken = "api-token-0000000000000000000000000000"
	logger := slog.New(slog.DiscardHandler)
	providers := map[string]connectors.OAuth2Provider{"github": {
		AuthorizeURL: "https://github.example/login/oauth/authorize", TokenURL: provider.URL,
		Scopes: []string{"public_repo"}, PKCE: true, ClientID: "area", ClientSecret: secret.New("secret"),
	}}
	callers := connectors.NewCallers(config.CallerTokens{
		API:       secret.New(apiToken),
		Scheduler: secret.New("scheduler-token-111111111111111111111"),
		Worker:    secret.New("worker-token-2222222222222222222222222"),
	})
	client := outbound.New(outbound.Timeouts{Connect: time.Second, Header: 2 * time.Second, Total: 3 * time.Second})
	connectorsServer := httptest.NewServer(connectors.NewRouter(callers,
		connectors.NewServer(nil, providers, nil, connectors.NewPostgresStore(connectorsPool, testCipher(t, 1)), client, logger), logger))
	t.Cleanup(connectorsServer.Close)
	linker, err := connectorsclient.New(config.ConnectorsClient{URL: connectorsServer.URL + connectors.BaseURL, Token: secret.New(apiToken)})
	if err != nil {
		t.Fatal(err)
	}
	links := subscriptions.NewService(subscriptions.NewPostgresStore(apiPool), linker, "http://localhost:8080", "http://localhost:4200")

	// The API opens the flow: the consent page carries the state and the
	// challenge.
	consent, err := links.Authorize(ctx, owner, "github", subscriptions.ClientWeb)
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	query := mustQuery(t, consent)
	state := query.Get("state")
	challenge = query.Get("code_challenge")
	if query.Get("redirect_uri") != "http://localhost:8080/api/subscriptions/github/callback" || challenge == "" {
		t.Fatalf("consent page %s: want the callback of the API and a challenge", consent)
	}

	// The browser comes back to the API, which sends it to the web client.
	location, err := links.Callback(ctx, "github", state, "the-code", "")
	if err != nil || !strings.HasPrefix(location, "http://localhost:4200/subscriptions/callback#") {
		t.Fatalf("Callback() = %q, %v, want the web client", location, err)
	}

	// The web client ends the flow with the session of the user.
	got, err := links.Complete(ctx, owner, "github", state, "the-code")
	if err != nil || got != "active" {
		t.Fatalf("Complete() = %q, %v, want active", got, err)
	}
	var access []byte
	if err := migrator.QueryRow(ctx, "SELECT access_token FROM subscription WHERE user_id = $1 AND service = 'github'",
		owner).Scan(&access); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(access, []byte("user-token")) || opened(t, access, owner, "github", tokencrypt.AccessToken) != "user-token" {
		t.Fatalf("stored %x, want the token of the provider, sealed", access)
	}
	if list, err := links.List(ctx, owner); err != nil || len(list) != 1 || list[0].State != "active" {
		t.Fatalf("List() = %v, %v, want github active", list, err)
	}

	// The criterion of #39: the state cannot be replayed.
	if _, err := links.Complete(ctx, owner, "github", state, "the-code"); !errors.Is(err, subscriptions.ErrInvalidState) {
		t.Fatalf("replay: got %v, want ErrInvalidState", err)
	}
}

func mustQuery(t *testing.T, address string) url.Values {
	t.Helper()
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatalf("parse %q: %v", address, err)
	}
	return parsed.Query()
}

// s256 is the PKCE challenge of a verifier (RFC 7636, section 4.2).
func s256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// testCipher seals the tokens of these tests with a key of 32 bytes equal to
// b (ADR 0027).
func testCipher(t *testing.T, b byte) *tokencrypt.Cipher {
	t.Helper()
	key, err := tokencrypt.NewKey(bytes.Repeat([]byte{b}, tokencrypt.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return tokencrypt.New(key)
}

// opened returns the token that testCipher(t, 1) sealed in sealed, for the
// column of the subscription of user to service.
func opened(t *testing.T, sealed []byte, user uuid.UUID, service string, column tokencrypt.Column) string {
	t.Helper()
	token, err := testCipher(t, 1).Open(sealed, tokencrypt.Place{UserID: user, Service: service, Column: column})
	if err != nil {
		t.Fatalf("open the %s of %s: %v", column, service, err)
	}
	return token.Reveal()
}
