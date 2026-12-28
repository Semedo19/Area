package connectors_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/outbound"
	"area/server/internal/secret"
)

// Valid values of a link request (RFC 7636, appendix B).
const (
	challenge   = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	verifier    = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	callbackURI = "http://localhost:8080/api/subscriptions/github/callback"
	userID      = "00000000-0000-0000-0000-00000000000a"
)

// fakeProvider is the token endpoint of a service. The code chooses the
// answer, so that one test covers each way an exchange ends.
func fakeProvider(t *testing.T) (*httptest.Server, *url.Values) {
	t.Helper()
	var received url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		received = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		switch r.PostForm.Get("code") {
		case "good":
			_, _ = io.WriteString(w, `{"access_token":"at-1","refresh_token":"rt-1","expires_in":3600,"token_type":"bearer"}`)
		case "forever":
			_, _ = io.WriteString(w, `{"access_token":"at-2","token_type":"bearer","scope":"public_repo"}`)
		case "all-scopes":
			// The order of the scopes does not matter.
			_, _ = io.WriteString(w, `{"access_token":"at-3","token_type":"Bearer","scope":"mail.send mail.read"}`)
		case "one-scope":
			_, _ = io.WriteString(w, `{"access_token":"at-4","token_type":"Bearer","scope":"mail.read"}`)
		case "github-wrong":
			// GitHub answers its errors in a 200.
			_, _ = io.WriteString(w, `{"error":"bad_verification_code"}`)
		case "expired":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
		case "bad-secret":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"invalid_client"}`)
		case "down":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "limited":
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"rate_limit_exceeded"}`)
		case "malformed":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_request"}`)
		case "html":
			_, _ = io.WriteString(w, "<html>maintenance</html>")
		case "empty":
			_, _ = io.WriteString(w, `{}`)
		case "bot":
			// Discord, after the bot was added: the server, and a user token.
			_, _ = io.WriteString(w, `{"access_token":"user-token","refresh_token":"user-refresh","expires_in":604800,"token_type":"Bearer","scope":"bot","guild":{"id":"1572660253781262407","name":"Area"}}`)
		case "bot-no-token":
			// The same, without the token of the user, which is dropped anyway.
			_, _ = io.WriteString(w, `{"token_type":"Bearer","scope":"","guild":{"id":"1572660253781262407","name":"Area"}}`)
		case "bot-no-guild":
			_, _ = io.WriteString(w, `{"access_token":"user-token","token_type":"Bearer","scope":"bot"}`)
		case "bot-bad-guild":
			_, _ = io.WriteString(w, `{"access_token":"user-token","token_type":"Bearer","guild":{"id":"../../users/"}}`)
		}
	}))
	t.Cleanup(server.Close)
	return server, &received
}

// fakeStore records the subscriptions as the connectors would, finds those
// of subscriptions, renews them with refreshTokens, and records the pauses.
// With failure set, Find fails as an unreachable database would; with
// pauseFailure set, NeedsReconnect does.
type fakeStore struct {
	mu            sync.Mutex
	linked        []linked
	subscriptions map[subscriptionKey]connectors.Subscription
	refreshTokens map[subscriptionKey]string
	found         []subscriptionKey
	paused        []paused
	renewed       int
	failure       error
	pauseFailure  error
}

type paused struct {
	subscriptionKey
	seen connectors.Subscription
}

type subscriptionKey struct {
	userID  uuid.UUID
	service string
}

type linked struct {
	userID  uuid.UUID
	service string
	tokens  connectors.Tokens
}

func (s *fakeStore) Link(_ context.Context, userID uuid.UUID, service string, tokens connectors.Tokens) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.linked = append(s.linked, linked{userID, service, tokens})
	return "active", nil
}

func (s *fakeStore) Find(_ context.Context, userID uuid.UUID, service string) (connectors.Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil {
		return connectors.Subscription{}, s.failure
	}
	s.found = append(s.found, subscriptionKey{userID, service})
	sub, ok := s.subscriptions[subscriptionKey{userID, service}]
	if !ok {
		return connectors.Subscription{}, connectors.ErrNotLinked
	}
	return sub, nil
}

func (s *fakeStore) NeedsReconnect(_ context.Context, userID uuid.UUID, service string, seen connectors.Subscription) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pauseFailure != nil {
		return false, s.pauseFailure
	}
	s.paused = append(s.paused, paused{subscriptionKey{userID, service}, seen})
	return true, nil
}

// Renew holds the lock of the store, as the row lock of PostgresStore: a
// Subscription is still the one seen while its access token is the same.
func (s *fakeStore) Renew(ctx context.Context, userID uuid.UUID, service string, seen connectors.Subscription,
	renew connectors.RenewFunc,
) (connectors.Subscription, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := subscriptionKey{userID, service}
	sub, ok := s.subscriptions[key]
	if !ok {
		return connectors.Subscription{}, false, connectors.ErrNotLinked
	}
	if sub.Access.Reveal() != seen.Access.Reveal() || sub.State != "active" || !sub.Refreshable {
		return sub, false, nil
	}
	tokens, err := renew(ctx, secret.New(s.refreshTokens[key]))
	if err != nil {
		return connectors.Subscription{}, false, err
	}
	sub.Access, sub.ExpiresAt = secret.New(tokens.Access), tokens.ExpiresAt
	if tokens.Refresh != "" {
		s.refreshTokens[key] = tokens.Refresh
	}
	s.subscriptions[key] = sub
	s.renewed++
	return sub, true, nil
}

// linkRouter serves the internal API with github, discord and gmail linked through
// provider, and gitlab listed without its client.
func linkRouter(t *testing.T, tokenURL string, pkce bool, store *fakeStore) http.Handler {
	t.Helper()
	providers := map[string]connectors.OAuth2Provider{
		"github": {
			AuthorizeURL: "https://provider.example/authorize?allow_signup=false", TokenURL: tokenURL,
			Scopes: []string{"public_repo", "read:user"}, PKCE: pkce, ClientID: "area-client", ClientSecret: secret.New("area-secret"),
		},
		"discord": {
			AuthorizeURL: "https://discord.example/authorize", TokenURL: tokenURL, Scopes: []string{"bot"},
			AddsBot: true, ClientID: "area-client", ClientSecret: secret.New("area-secret"),
		},
		"gmail": {
			AuthorizeURL: "https://google.example/authorize", TokenURL: tokenURL, Scopes: []string{"mail.read", "mail.send"},
			PKCE: pkce, PartialGrant: true, ClientID: "area-client", ClientSecret: secret.New("area-secret"),
		},
		"gitlab": {AuthorizeURL: "https://gitlab.example/authorize", TokenURL: tokenURL},
	}
	logger := slog.New(slog.DiscardHandler)
	callers := connectors.NewCallers(config.CallerTokens{
		API: secret.New(apiToken), Scheduler: secret.New(schedulerToken), Worker: secret.New(workerToken),
	})
	client := outbound.New(outbound.Timeouts{Connect: time.Second, Header: 2 * time.Second, Total: 3 * time.Second})
	return connectors.NewRouter(callers, connectors.NewServer(nil, providers, nil, store, client, logger), logger)
}

// post sends a request of the API to router.
func post(t *testing.T, router http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func authorizationBody(state, challenge, redirect string) string {
	return `{"state":"` + state + `","code_challenge":"` + challenge + `","redirect_uri":"` + redirect + `"}`
}

func linkBody(user, code, verifier, redirect string) string {
	return `{"user_id":"` + user + `","code":"` + code + `","code_verifier":"` + verifier + `","redirect_uri":"` + redirect + `"}`
}

func TestBuildAuthorizationURLAddsTheClientAndTheChallenge(t *testing.T) {
	for _, pkce := range []bool{true, false} {
		router := linkRouter(t, "https://provider.example/token", pkce, &fakeStore{})

		rec := post(t, router, "/internal/subscriptions/github/authorization-url", authorizationBody("the-state", challenge, callbackURI))

		var answer connectorsapi.AuthorizationURL
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &answer) != nil {
			t.Fatalf("got %d %s, want 200", rec.Code, rec.Body)
		}
		address, _ := url.Parse(answer.AuthorizationUrl)
		query := address.Query()
		if address.Host != "provider.example" || address.Path != "/authorize" || query.Get("allow_signup") != "false" {
			t.Fatalf("address = %s, want the authorize URL of the provider, with its own parameters", address)
		}
		want := map[string]string{
			"response_type": "code", "client_id": "area-client", "redirect_uri": callbackURI,
			"scope": "public_repo read:user", "state": "the-state",
		}
		for key, value := range want {
			if query.Get(key) != value {
				t.Errorf("%s = %q, want %q", key, query.Get(key), value)
			}
		}
		if pkce != (query.Get("code_challenge") == challenge && query.Get("code_challenge_method") == "S256") {
			t.Errorf("PKCE %t: challenge %q, method %q", pkce, query.Get("code_challenge"), query.Get("code_challenge_method"))
		}
	}
}

func TestLinkSubscriptionRecordsTheTokens(t *testing.T) {
	provider, received := fakeProvider(t)
	store := &fakeStore{}
	router := linkRouter(t, provider.URL, true, store)

	before := time.Now()
	rec := post(t, router, "/internal/subscriptions/github/link", linkBody(userID, "good", verifier, callbackURI))

	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"service":"github","state":"active"}` {
		t.Fatalf("got %d %s, want 200 with an active subscription and no token", rec.Code, rec.Body)
	}
	form := map[string]string{
		"grant_type": "authorization_code", "code": "good", "redirect_uri": callbackURI,
		"client_id": "area-client", "client_secret": "area-secret", "code_verifier": verifier,
	}
	for key, value := range form {
		if received.Get(key) != value {
			t.Errorf("token request: %s = %q, want %q", key, received.Get(key), value)
		}
	}
	got := store.linked[0]
	if got.userID.String() != userID || got.service != "github" || got.tokens.Access != "at-1" || got.tokens.Refresh != "rt-1" {
		t.Fatalf("recorded %+v, want the user, the service and both tokens", got)
	}
	if expiry := got.tokens.ExpiresAt.Sub(before); expiry < time.Hour-time.Minute || expiry > time.Hour+time.Minute {
		t.Fatalf("access token expires in %s, want about one hour", expiry)
	}
}

func TestLinkSubscriptionKeepsATokenWithoutExpiry(t *testing.T) {
	provider, received := fakeProvider(t)
	store := &fakeStore{}
	router := linkRouter(t, provider.URL, false, store)

	rec := post(t, router, "/internal/subscriptions/github/link", linkBody(userID, "forever", verifier, callbackURI))

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s, want 200", rec.Code, rec.Body)
	}
	if received.Has("code_verifier") {
		t.Fatal("the verifier went to a service that does not accept PKCE")
	}
	if got := store.linked[0].tokens; got.Access != "at-2" || got.Refresh != "" || !got.ExpiresAt.IsZero() {
		t.Fatalf("recorded %+v, want an access token without refresh token nor expiry", got)
	}
}

func TestLinkSubscriptionAnswersWhatTheServiceSays(t *testing.T) {
	tests := []struct {
		code   string
		status int
		want   connectorsapi.InternalErrorCode
	}{
		{"github-wrong", http.StatusBadRequest, connectorsapi.InternalErrorCodeCodeRejected},
		{"expired", http.StatusBadRequest, connectorsapi.InternalErrorCodeCodeRejected},
		{"bad-secret", http.StatusServiceUnavailable, connectorsapi.InternalErrorCodeServiceNotConfigured},
		{"down", http.StatusBadGateway, connectorsapi.InternalErrorCodeProviderUnavailable},
		{"limited", http.StatusBadGateway, connectorsapi.InternalErrorCodeProviderUnavailable},
		{"malformed", http.StatusBadRequest, connectorsapi.InternalErrorCodeCodeRejected},
		{"html", http.StatusBadGateway, connectorsapi.InternalErrorCodeProviderUnavailable},
		{"empty", http.StatusBadGateway, connectorsapi.InternalErrorCodeProviderUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			provider, _ := fakeProvider(t)
			store := &fakeStore{}
			router := linkRouter(t, provider.URL, true, store)

			rec := post(t, router, "/internal/subscriptions/github/link", linkBody(userID, tt.code, verifier, callbackURI))

			wantError(t, rec, tt.status, tt.want)
			if len(store.linked) != 0 {
				t.Fatalf("%d subscriptions recorded, want none", len(store.linked))
			}
		})
	}
}

func TestLinkSubscriptionAnswersAnUnreachableService(t *testing.T) {
	provider, _ := fakeProvider(t)
	tokenURL := provider.URL
	provider.Close()
	router := linkRouter(t, tokenURL, true, &fakeStore{})

	rec := post(t, router, "/internal/subscriptions/github/link", linkBody(userID, "good", verifier, callbackURI))

	wantError(t, rec, http.StatusBadGateway, connectorsapi.InternalErrorCodeProviderUnavailable)
}

func TestLinkOperationsRefuseAServiceTheyCannotLink(t *testing.T) {
	tests := []struct {
		service string
		status  int
		code    connectorsapi.InternalErrorCode
	}{
		{"nope", http.StatusNotFound, connectorsapi.InternalErrorCodeUnknownService},
		{"gitlab", http.StatusServiceUnavailable, connectorsapi.InternalErrorCodeServiceNotConfigured},
	}
	for _, tt := range tests {
		t.Run(tt.service, func(t *testing.T) {
			router := linkRouter(t, "https://provider.example/token", true, &fakeStore{})

			wantError(t, post(t, router, "/internal/subscriptions/"+tt.service+"/authorization-url",
				authorizationBody("s", challenge, callbackURI)), tt.status, tt.code)
			wantError(t, post(t, router, "/internal/subscriptions/"+tt.service+"/link",
				linkBody(userID, "good", verifier, callbackURI)), tt.status, tt.code)
		})
	}
}

func TestLinkOperationsCheckTheirFields(t *testing.T) {
	tests := []struct {
		name, path, body string
	}{
		{"an empty state", "authorization-url", authorizationBody("", challenge, callbackURI)},
		{"a short challenge", "authorization-url", authorizationBody("s", challenge[:42], callbackURI)},
		{"a relative callback", "authorization-url", authorizationBody("s", challenge, "/api/subscriptions/github/callback")},
		{"no user", "link", `{"code":"good","code_verifier":"` + verifier + `","redirect_uri":"` + callbackURI + `"}`},
		{"an empty code", "link", linkBody(userID, "", verifier, callbackURI)},
		{"a short verifier", "link", linkBody(userID, "good", verifier[:42], callbackURI)},
		{"a callback of another scheme", "link", linkBody(userID, "good", verifier, "ftp://localhost/callback")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}
			router := linkRouter(t, "https://provider.example/token", true, store)

			rec := post(t, router, "/internal/subscriptions/github/"+tt.path, tt.body)

			wantError(t, rec, http.StatusBadRequest, connectorsapi.InternalErrorCodeInvalidRequest)
			if len(store.linked) != 0 {
				t.Fatalf("%d subscriptions recorded, want none", len(store.linked))
			}
		})
	}
}

// A link that adds the bot records the server that Discord names in its
// answer, and drops the token of the user (ADR 0019). It needs no such token.
func TestLinkSubscriptionKeepsTheServerOfTheBot(t *testing.T) {
	for _, code := range []string{"bot", "bot-no-token"} {
		t.Run(code, func(t *testing.T) {
			provider, _ := fakeProvider(t)
			store := &fakeStore{}
			router := linkRouter(t, provider.URL, false, store)

			rec := post(t, router, "/internal/subscriptions/discord/link", linkBody(userID, code, verifier, callbackURI))

			if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"service":"discord","state":"active"}` {
				t.Fatalf("got %d %s, want 200 with an active subscription", rec.Code, rec.Body)
			}
			got := store.linked[0]
			if got.service != "discord" || got.tokens != (connectors.Tokens{Account: "1572660253781262407"}) {
				t.Fatalf("recorded %+v, want the server alone, without the token of the user", got)
			}
		})
	}
}

// Without a server in the answer, or with one that is not a Discord id,
// nothing is recorded: the guild_id of the callback is never read instead.
func TestLinkSubscriptionRefusesABotWithoutServer(t *testing.T) {
	for _, code := range []string{"bot-no-guild", "bot-bad-guild"} {
		t.Run(code, func(t *testing.T) {
			provider, _ := fakeProvider(t)
			store := &fakeStore{}
			router := linkRouter(t, provider.URL, false, store)

			rec := post(t, router, "/internal/subscriptions/discord/link", linkBody(userID, code, verifier, callbackURI))

			if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "provider_unavailable") {
				t.Fatalf("got %d %s, want 502 provider_unavailable", rec.Code, rec.Body)
			}
			if len(store.linked) != 0 {
				t.Fatalf("recorded %+v, want nothing", store.linked)
			}
		})
	}
}

// Google lets the user grant only some of the scopes. Such a link is refused,
// and nothing is recorded: otherwise the nodes that need the others would
// fail at each run (#87). An answer without scopes granted them all.
func TestLinkSubscriptionRefusesAPartialGrant(t *testing.T) {
	tests := []struct {
		code   string
		status int
	}{
		{"all-scopes", http.StatusOK},
		{"good", http.StatusOK},
		{"one-scope", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			provider, _ := fakeProvider(t)
			store := &fakeStore{}
			router := linkRouter(t, provider.URL, true, store)

			rec := post(t, router, "/internal/subscriptions/gmail/link", linkBody(userID, tt.code, verifier, callbackURI))

			if tt.status == http.StatusOK {
				if rec.Code != http.StatusOK || len(store.linked) != 1 {
					t.Fatalf("got %d %s, %d recorded, want a link", rec.Code, rec.Body, len(store.linked))
				}
				return
			}
			wantError(t, rec, tt.status, connectorsapi.InternalErrorCodeCodeRejected)
			if len(store.linked) != 0 {
				t.Fatalf("recorded %+v, want nothing", store.linked)
			}
		})
	}
}
