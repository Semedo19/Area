package connectors_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"area/server/internal/connectors"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/tokencrypt"
)

// These tests check what a node gets when its stored token cannot be read
// (ADR 0027, completing ADR 0013): an altered token is rejected like a token
// that the service refuses, and a token of a key that the connectors do not
// hold is an error of the connectors, which pauses nothing.

// loggedRouter is subscribedRouter, with its logs written to the returned
// buffer, in JSON.
func loggedRouter(t *testing.T, apiURL string, store *fakeStore) (http.Handler, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	return subscribedRouterLogging(t, apiURL, store, slog.New(slog.NewJSONHandler(&logs, nil))), &logs
}

// alteredStore holds the Subscription of owner to chat as Find gives it when
// its token was altered in the database: without the token.
func alteredStore() (*fakeStore, connectors.Subscription) {
	altered := connectors.Subscription{State: "active", TokenAltered: true, Account: "owner-server"}
	return subscriptions(map[subscriptionKey]connectors.Subscription{{owner, "chat"}: altered}), altered
}

// An altered token holds the run and pauses its Subscription, without any
// call to the service; the log names the run and the service, never a token.
func TestExecuteReactionPausesTheSubscriptionOfAnAlteredToken(t *testing.T) {
	api, calls := chatService(t)
	store, altered := alteredStore()
	router, logs := loggedRouter(t, api.URL, store)

	wantFailure(t, executeAs(t, router, owner, "chat.whoami"), connectorsapi.ReactionErrorCodeTokenRejected)
	if calls.Load() != 0 {
		t.Error("the service was called with an altered token")
	}
	if len(store.paused) != 1 || store.paused[0].subscriptionKey != (subscriptionKey{owner, "chat"}) || store.paused[0].seen != altered {
		t.Fatalf("paused %+v, want the Subscription of owner to chat, as it was read", store.paused)
	}
	for _, want := range []string{`"level":"WARN"`, "stored token altered", `"run_id":"00000000-0000-0000-0000-00000000000a"`, `"service":"chat"`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs %s, want %s", logs, want)
		}
	}
	if strings.Contains(logs.String(), "Bearer") {
		t.Errorf("logs %s show an Authorization", logs)
	}
}

// The scheduler gets the same answer, and stops polling the Subscription,
// now paused (ADR 0010).
func TestPollActionPausesTheSubscriptionOfAnAlteredToken(t *testing.T) {
	api, calls := chatService(t)
	store, _ := alteredStore()
	router, logs := loggedRouter(t, api.URL, store)

	wantFailure(t, pollAs(t, router, schedulerToken, owner, "chat.seen"), connectorsapi.ReactionErrorCodeTokenRejected)
	if calls.Load() != 0 || len(store.paused) != 1 {
		t.Fatalf("%d calls, paused %+v; want no call and the Subscription paused", calls.Load(), store.paused)
	}
	if !strings.Contains(logs.String(), `"watch_id":"00000000-0000-0000-0000-00000000000b"`) {
		t.Errorf("logs %s do not name the watch", logs)
	}
}

// A token sealed by a key that the connectors do not hold is their own
// error: a 500, which the worker takes for connectors_unavailable and tries
// again. Nothing is paused: once the key is back, every run goes on. The log
// names the key that is missing.
func TestExecuteReactionAnswersATokenOfAnUnknownKey(t *testing.T) {
	api, calls := chatService(t)
	store := &fakeStore{failure: fmt.Errorf("open the access token: %w: key 0a1b2c3d", tokencrypt.ErrUnknownKey)}
	router, logs := loggedRouter(t, api.URL, store)

	rec := executeAs(t, router, owner, "chat.whoami")
	wantError(t, rec, http.StatusInternalServerError, connectorsapi.InternalErrorCodeInternalError)
	if calls.Load() != 0 || len(store.paused) != 0 {
		t.Fatalf("%d calls, paused %+v; want neither", calls.Load(), store.paused)
	}
	if !strings.Contains(logs.String(), `"level":"ERROR"`) || !strings.Contains(logs.String(), "key 0a1b2c3d") {
		t.Errorf("logs %s, want an error naming the key", logs)
	}
	if strings.Contains(rec.Body.String(), "0a1b2c3d") {
		t.Errorf("answered %s, want no detail", rec.Body)
	}
}
