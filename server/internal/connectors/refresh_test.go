package connectors_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"area/server/internal/connectors"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/secret"
)

// These tests check the renewal of the delegated tokens (#82, ADR 0008): an
// access token about to expire is renewed before the call, a token that the
// service refuses is renewed once and the call made once more, and a refresh
// token that the service refuses pauses the Subscription (ADR 0013).

// Secrets of the client of this server at the fake service, which no log
// may show.
const (
	clientID     = "chat-client"
	clientSecret = "chat-client-secret" //nolint:gosec // a fake secret of the test
)

// tokenEndpoint is the token endpoint of chat. The refresh token chooses the
// answer, so that one test covers each way a refresh ends.
type tokenEndpoint struct {
	*httptest.Server
	calls    atomic.Int32
	mu       sync.Mutex
	received url.Values
}

func newTokenEndpoint(t *testing.T) *tokenEndpoint {
	t.Helper()
	e := &tokenEndpoint{}
	e.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.calls.Add(1)
		_ = r.ParseForm()
		e.mu.Lock()
		e.received = r.PostForm
		e.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.PostForm.Get("refresh_token") {
		case "rt-good":
			// Google: a new access token for an hour, no new refresh token.
			_, _ = io.WriteString(w, `{"access_token":"at-fresh","expires_in":3599,"token_type":"Bearer"}`)
		case "rt-rotate":
			// A GitHub App: a new refresh token at each refresh.
			_, _ = io.WriteString(w, `{"access_token":"at-fresh","refresh_token":"rt-next","expires_in":28800,"token_type":"bearer"}`)
		case "rt-still-revoked":
			_, _ = io.WriteString(w, `{"access_token":"revoked","expires_in":3599}`)
		case "rt-revoked":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`)
		case "rt-bad-scope":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_scope"}`)
		case "rt-bad-client":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"invalid_client"}`)
		case "rt-bad-request":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_request"}`)
		case "rt-bad-grant-type":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"unsupported_grant_type"}`)
		case "rt-limited":
			// An OAuth2 error in the body of a 429 is still a limit.
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"rate_limit_exceeded"}`)
		case "rt-down":
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	t.Cleanup(e.Close)
	return e
}

func (e *tokenEndpoint) form() url.Values {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.received
}

// refreshRouter serves the internal API with chat linked through the token
// endpoint, the subscriptions of store, and its logs in the returned buffer.
func refreshRouter(t *testing.T, apiURL, tokenURL string, store *fakeStore) (http.Handler, *bytes.Buffer) {
	t.Helper()
	providers := map[string]connectors.OAuth2Provider{"chat": {
		AuthorizeURL: "https://chat.example/authorize", TokenURL: tokenURL,
		ClientID: clientID, ClientSecret: secret.New(clientSecret),
	}}
	var logs bytes.Buffer
	return chatRouter(t, apiURL, providers, store, slog.New(slog.NewJSONHandler(&logs, nil))), &logs
}

// refreshable is the Subscription of owner to chat, with access, expiring at
// expiresAt, and the refresh token refresh.
func refreshable(access string, expiresAt time.Time, refresh string) *fakeStore {
	return &fakeStore{
		subscriptions: map[subscriptionKey]connectors.Subscription{
			{owner, "chat"}: {State: "active", Access: secret.New(access), ExpiresAt: expiresAt, Refreshable: true},
		},
		refreshTokens: map[subscriptionKey]string{{owner, "chat"}: refresh},
	}
}

// wantAuth checks a 200 whose node saw the token.
func wantAuth(t *testing.T, rec *httptest.ResponseRecorder, token string) {
	t.Helper()
	var body connectorsapi.ReactionResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("got %d %s, want 200", rec.Code, rec.Body)
	}
	if body.Outputs["auth"] != "Bearer "+token {
		t.Fatalf("the node sent %v, want Bearer %s", body.Outputs["auth"], token)
	}
}

// wantNoSecret checks that logs show no token nor the client secret.
func wantNoSecret(t *testing.T, logs *bytes.Buffer) {
	t.Helper()
	for _, s := range []string{"at-", "rt-", clientSecret} {
		if strings.Contains(logs.String(), s) {
			t.Errorf("logs %s show %q", logs, s)
		}
	}
}

// A token that expires within a minute is renewed before the call: the node
// gets the new one, the store keeps it, and the log notes the renewal.
func TestExecuteReactionRenewsATokenAboutToExpire(t *testing.T) {
	api, calls := chatService(t)
	endpoint := newTokenEndpoint(t)
	store := refreshable("at-old", time.Now().Add(30*time.Second), "rt-good")
	router, logs := refreshRouter(t, api.URL, endpoint.URL, store)

	wantAuth(t, executeAs(t, router, owner, "chat.whoami"), "at-fresh")
	form := endpoint.form()
	if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != "rt-good" ||
		form.Get("client_id") != clientID || form.Get("client_secret") != clientSecret {
		t.Errorf("the service received %v, want a refresh of rt-good by the client of this server", form)
	}
	sub := store.subscriptions[subscriptionKey{owner, "chat"}]
	if store.renewed != 1 || sub.Access.Reveal() != "at-fresh" || time.Until(sub.ExpiresAt) < 59*time.Minute {
		t.Errorf("store renewed %d times, holds %+v; want the new token, for an hour", store.renewed, sub)
	}
	if store.refreshTokens[subscriptionKey{owner, "chat"}] != "rt-good" {
		t.Error("a refresh without a new refresh token dropped the old one")
	}
	if calls.Load() != 1 {
		t.Errorf("%d calls to the service, want 1", calls.Load())
	}
	if !strings.Contains(logs.String(), "access token renewed") || !strings.Contains(logs.String(), `"service":"chat"`) {
		t.Errorf("logs %s do not note the renewal", logs)
	}
	wantNoSecret(t, logs)
}

// A token valid for more than a minute is used as is.
func TestExecuteReactionKeepsATokenStillValid(t *testing.T) {
	api, _ := chatService(t)
	endpoint := newTokenEndpoint(t)
	store := refreshable("at-old", time.Now().Add(2*time.Minute), "rt-good")
	router, _ := refreshRouter(t, api.URL, endpoint.URL, store)

	wantAuth(t, executeAs(t, router, owner, "chat.whoami"), "at-old")
	if endpoint.calls.Load() != 0 {
		t.Errorf("%d refreshes, want none", endpoint.calls.Load())
	}
}

// A service that gives a new refresh token at each refresh: the store keeps
// the new one, the old one is never presented again.
func TestExecuteReactionKeepsTheNewRefreshToken(t *testing.T) {
	api, _ := chatService(t)
	endpoint := newTokenEndpoint(t)
	store := refreshable("at-old", time.Now().Add(-time.Minute), "rt-rotate")
	router, _ := refreshRouter(t, api.URL, endpoint.URL, store)

	wantAuth(t, executeAs(t, router, owner, "chat.whoami"), "at-fresh")
	if got := store.refreshTokens[subscriptionKey{owner, "chat"}]; got != "rt-next" {
		t.Errorf("store keeps refresh token %q, want rt-next", got)
	}
}

// Calls that all find the token about to expire renew it once: the others
// wait for the lock, then use the new token (ADR 0008).
func TestConcurrentCallsRenewATokenOnce(t *testing.T) {
	api, _ := chatService(t)
	endpoint := newTokenEndpoint(t)
	store := refreshable("at-old", time.Now().Add(10*time.Second), "rt-rotate")
	router, _ := refreshRouter(t, api.URL, endpoint.URL, store)

	const callers = 8
	recs := make([]*httptest.ResponseRecorder, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() { recs[i] = executeAs(t, router, owner, "chat.whoami") })
	}
	wg.Wait()
	for _, rec := range recs {
		wantAuth(t, rec, "at-fresh")
	}
	if endpoint.calls.Load() != 1 {
		t.Errorf("%d refreshes, want 1", endpoint.calls.Load())
	}
}

// A token that the service refuses before its expiry is renewed, and the
// call made once more, which succeeds: nothing is paused.
func TestExecuteReactionRenewsARefusedTokenAndCallsAgain(t *testing.T) {
	api, calls := chatService(t)
	endpoint := newTokenEndpoint(t)
	store := refreshable("expired", time.Now().Add(time.Hour), "rt-good")
	router, _ := refreshRouter(t, api.URL, endpoint.URL, store)

	wantAuth(t, executeAs(t, router, owner, "chat.whoami"), "at-fresh")
	if calls.Load() != 2 || endpoint.calls.Load() != 1 || len(store.paused) != 0 {
		t.Errorf("%d calls, %d refreshes, paused %v; want 2 calls, 1 refresh, no pause",
			calls.Load(), endpoint.calls.Load(), store.paused)
	}
}

// The scheduler gets the same renewal: a hook goes on past the lifetime of
// its access token.
func TestPollActionRenewsARefusedTokenAndPollsAgain(t *testing.T) {
	api, _ := chatService(t)
	endpoint := newTokenEndpoint(t)
	store := refreshable("expired", time.Now().Add(time.Hour), "rt-good")
	router, _ := refreshRouter(t, api.URL, endpoint.URL, store)

	rec := pollAs(t, router, schedulerToken, owner, "chat.seen")
	var result connectorsapi.PollResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil || len(result.Occurrences) != 1 {
		t.Fatalf("got %d %s, want 200 with one occurrence", rec.Code, rec.Body)
	}
	if result.Occurrences[0].Outputs["auth"] != "Bearer at-fresh" {
		t.Errorf("the Action sent %v, want the new token", result.Occurrences[0].Outputs["auth"])
	}
}

// A token still refused after its renewal pauses the Subscription: one
// refresh and one more call, never a loop.
func TestExecuteReactionPausesATokenRefusedAfterItsRenewal(t *testing.T) {
	api, calls := chatService(t)
	endpoint := newTokenEndpoint(t)
	store := refreshable("expired", time.Now().Add(time.Hour), "rt-still-revoked")
	router, _ := refreshRouter(t, api.URL, endpoint.URL, store)

	wantFailure(t, executeAs(t, router, owner, "chat.whoami"), connectorsapi.ReactionErrorCodeTokenRejected)
	if calls.Load() != 2 || endpoint.calls.Load() != 1 {
		t.Errorf("%d calls, %d refreshes; want 2 and 1", calls.Load(), endpoint.calls.Load())
	}
	if len(store.paused) != 1 || store.paused[0].seen.Access.Reveal() != "revoked" {
		t.Fatalf("paused %+v, want the Subscription with its renewed token", store.paused)
	}
}

// A refresh token that the service refuses for good, invalid_grant or
// invalid_scope, pauses
// the Subscription, without any other call to the service (ADR 0013).
func TestExecuteReactionPausesARefusedRefreshToken(t *testing.T) {
	for _, tc := range []struct {
		name, refresh string
		expiresAt     time.Time
	}{
		{"before the call", "rt-revoked", time.Now().Add(-time.Minute)},
		{"after a 401", "rt-revoked", time.Now().Add(time.Hour)},
		{"invalid_scope, which a new link sets right", "rt-bad-scope", time.Now().Add(-time.Minute)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api, calls := chatService(t)
			endpoint := newTokenEndpoint(t)
			store := refreshable("expired", tc.expiresAt, tc.refresh)
			router, logs := refreshRouter(t, api.URL, endpoint.URL, store)

			wantFailure(t, executeAs(t, router, owner, "chat.whoami"), connectorsapi.ReactionErrorCodeTokenRejected)
			if len(store.paused) != 1 || store.paused[0].seen.Access.Reveal() != "expired" {
				t.Fatalf("paused %+v, want the Subscription as it was read", store.paused)
			}
			if endpoint.calls.Load() != 1 || calls.Load() > 1 {
				t.Errorf("%d refreshes, %d calls; want 1 refresh and no call after it", endpoint.calls.Load(), calls.Load())
			}
			wantNoSecret(t, logs)
		})
	}
}

// A service that does not renew the token, or limits the calls of this
// server, is worth another try: the run is retried later, and nothing is
// paused, even when the 429 carries an OAuth2 error.
func TestExecuteReactionRetriesARefreshThatTheServiceDidNotGive(t *testing.T) {
	for _, tc := range []struct {
		refresh string
		want    connectorsapi.ReactionErrorCode
	}{
		{"rt-down", connectorsapi.ReactionErrorCodeServiceUnavailable},
		{"rt-limited", connectorsapi.ReactionErrorCodeRateLimited},
	} {
		t.Run(tc.refresh, func(t *testing.T) {
			api, calls := chatService(t)
			endpoint := newTokenEndpoint(t)
			store := refreshable("at-old", time.Now().Add(-time.Minute), tc.refresh)
			router, logs := refreshRouter(t, api.URL, endpoint.URL, store)

			rec := executeAs(t, router, owner, "chat.whoami")
			wantFailure(t, rec, tc.want)
			var failure connectorsapi.ReactionFailure
			_ = json.Unmarshal(rec.Body.Bytes(), &failure)
			if !failure.Retryable || calls.Load() != 0 || len(store.paused) != 0 || store.renewed != 0 {
				t.Errorf("retryable %t, %d calls, paused %v, renewed %d; want a retry, nothing else",
					failure.Retryable, calls.Load(), store.paused, store.renewed)
			}
			wantNoSecret(t, logs)
		})
	}
}

// A client or a request of this server that the service refuses fails for
// good, logged as an error: linking again would not help, so nothing is
// paused.
func TestExecuteReactionFailsWhenTheServiceRefusesThisServer(t *testing.T) {
	for refresh, oauthError := range map[string]string{
		"rt-bad-client":     "invalid_client",
		"rt-bad-request":    "invalid_request",
		"rt-bad-grant-type": "unsupported_grant_type",
	} {
		t.Run(oauthError, func(t *testing.T) {
			api, _ := chatService(t)
			endpoint := newTokenEndpoint(t)
			store := refreshable("at-old", time.Now().Add(-time.Minute), refresh)
			router, logs := refreshRouter(t, api.URL, endpoint.URL, store)

			wantFailure(t, executeAs(t, router, owner, "chat.whoami"), connectorsapi.ReactionErrorCodeForbidden)
			if len(store.paused) != 0 {
				t.Errorf("paused %v, want nothing", store.paused)
			}
			if !strings.Contains(logs.String(), `"level":"ERROR"`) || !strings.Contains(logs.String(), oauthError) {
				t.Errorf("logs %s, want an error naming %s", logs, oauthError)
			}
			wantNoSecret(t, logs)
		})
	}
}

// A token without a refresh token, such as GitHub's, is never renewed: the
// service refusing it pauses the Subscription at once.
func TestExecuteReactionPausesARefusedTokenWithoutRefreshToken(t *testing.T) {
	api, calls := chatService(t)
	endpoint := newTokenEndpoint(t)
	store := subscriptions(map[subscriptionKey]connectors.Subscription{
		{owner, "chat"}: {State: "active", Access: secret.New("revoked")},
	})
	router, _ := refreshRouter(t, api.URL, endpoint.URL, store)

	wantFailure(t, executeAs(t, router, owner, "chat.whoami"), connectorsapi.ReactionErrorCodeTokenRejected)
	if endpoint.calls.Load() != 0 || calls.Load() != 1 || len(store.paused) != 1 {
		t.Errorf("%d refreshes, %d calls, paused %v; want no refresh, 1 call, the pause",
			endpoint.calls.Load(), calls.Load(), store.paused)
	}
}
