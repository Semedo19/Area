package connectors_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/node"
	"area/server/internal/secret"
)

// These tests run ExecuteReaction with the Subscription of the user (#214):
// the node gets the token and the account of its own user, to its own
// service, and the failures of ADR 0013 when there is none.

var (
	owner    = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	other    = uuid.MustParse("00000000-0000-0000-0000-000000000002")
	stranger = uuid.MustParse("00000000-0000-0000-0000-000000000003")
)

// whoamiNode calls the fake service through the client it was given, and
// publishes what the service saw: the token, and the account it was given.
type whoamiNode struct{ apiURL string }

func (whoamiNode) Spec() node.Spec {
	return node.Spec{
		ID: "chat.whoami", Name: text("Who am I"), Description: text("Who am I"),
		Outputs: []node.Output{
			{ID: "auth", Type: node.TypeString, Name: text("auth")},
			{ID: "account", Type: node.TypeString, Name: text("account")},
		},
	}
}

func (whoamiNode) Validate(node.Values) []node.ParamError { return nil }

func (n whoamiNode) Execute(ctx context.Context, in node.ExecInput) (node.Values, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, n.apiURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := in.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, node.Permanent(node.CodeTokenRejected, "the service refuses the token")
	}
	var seen struct{ Auth string }
	if err := json.NewDecoder(resp.Body).Decode(&seen); err != nil {
		return nil, err
	}
	return node.Values{"auth": seen.Auth, "account": in.Account}, nil
}

// chatService is a fake service that answers, in JSON, the Authorization it
// received, and refuses the revoked and the expired tokens with 401.
func chatService(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		auth := r.Header.Get("Authorization")
		if auth == "Bearer revoked" || auth == "Bearer expired" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"auth": auth})
	}))
	t.Cleanup(server.Close)
	return server, &calls
}

// bearer adds the token to every request of client, as the credentials of a
// real service do.
type bearer struct {
	next  http.RoundTripper
	token secret.Value
}

func (b bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+b.token.Reveal())
	return b.next.RoundTrip(req)
}

// chatCredentials give the nodes of chat the token and the account of the
// Subscription.
var chatCredentials = map[string]connectors.Credential{
	"chat": func(client *http.Client, sub connectors.Subscription) (node.Call, error) {
		with := *client
		with.Transport = bearer{next: http.DefaultTransport, token: sub.Access}
		return node.Call{HTTP: &with, Account: sub.Account}, nil
	},
}

// subscribedRouter serves the internal API with chat.seen and chat.whoami
// calling api, and the subscriptions of store.
func subscribedRouter(t *testing.T, apiURL string, store *fakeStore) http.Handler {
	t.Helper()
	return subscribedRouterLogging(t, apiURL, store, slog.New(slog.DiscardHandler))
}

// subscribedRouterLogging is subscribedRouter, writing its logs to logger.
func subscribedRouterLogging(t *testing.T, apiURL string, store *fakeStore, logger *slog.Logger) http.Handler {
	t.Helper()
	return chatRouter(t, apiURL, nil, store, logger)
}

// chatRouter is subscribedRouterLogging, with chat linked through providers.
func chatRouter(t *testing.T, apiURL string, providers map[string]connectors.OAuth2Provider, store *fakeStore,
	logger *slog.Logger,
) http.Handler {
	t.Helper()
	reg, err := node.NewRegistry(node.Service{
		Spec:      node.ServiceSpec{ID: "chat", Name: text("Chat"), Description: text("Chat"), Subscription: node.SubscriptionOAuth2},
		Actions:   []node.Action{seenAction{apiURL: apiURL}},
		Reactions: []node.Reaction{whoamiNode{apiURL: apiURL}},
	})
	if err != nil {
		t.Fatal(err)
	}
	callers := connectors.NewCallers(config.CallerTokens{
		API: secret.New(apiToken), Scheduler: secret.New(schedulerToken), Worker: secret.New(workerToken),
	})
	return connectors.NewRouter(callers, connectors.NewServer(reg, providers, chatCredentials, store, http.DefaultClient, logger), logger)
}

// executeAs executes nodeType for user on router.
func executeAs(t *testing.T, router http.Handler, user uuid.UUID, nodeType string) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(map[string]any{
		"run_id": "00000000-0000-0000-0000-00000000000a", "node_id": "node_2",
		"user_id": user, "node_type": nodeType, "params": map[string]any{},
	})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/reactions/execute", strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+workerToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// wantFailure checks a 422 with code.
func wantFailure(t *testing.T, rec *httptest.ResponseRecorder, code connectorsapi.ReactionErrorCode) {
	t.Helper()
	var failure connectorsapi.ReactionFailure
	if rec.Code != http.StatusUnprocessableEntity || json.Unmarshal(rec.Body.Bytes(), &failure) != nil || failure.Code != code {
		t.Fatalf("got %d %s, want 422 %s", rec.Code, rec.Body, code)
	}
}

func subscriptions(subs map[subscriptionKey]connectors.Subscription) *fakeStore {
	return &fakeStore{subscriptions: subs}
}

// A node never gets the token of another user, nor of another service.
func TestExecuteReactionGivesTheNodeTheSubscriptionOfItsUser(t *testing.T) {
	api, _ := chatService(t)
	store := subscriptions(map[subscriptionKey]connectors.Subscription{
		{owner, "chat"}:   {State: "active", Access: secret.New("owner-chat"), Account: "owner-server"},
		{owner, "github"}: {State: "active", Access: secret.New("owner-github")},
		{other, "chat"}:   {State: "active", Access: secret.New("other-chat"), Account: "other-server"},
	})
	router := subscribedRouter(t, api.URL, store)

	for user, want := range map[uuid.UUID]map[string]any{
		owner: {"auth": "Bearer owner-chat", "account": "owner-server"},
		other: {"auth": "Bearer other-chat", "account": "other-server"},
	} {
		rec := executeAs(t, router, user, "chat.whoami")
		var body connectorsapi.ReactionResult
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
			t.Fatalf("%s: got %d %s, want 200", user, rec.Code, rec.Body)
		}
		if body.Outputs["auth"] != want["auth"] || body.Outputs["account"] != want["account"] {
			t.Errorf("%s: the node got %v, want %v", user, body.Outputs, want)
		}
	}
}

// Without a Subscription, the node fails for good, without any call to the
// service: the run can be replayed once the service is linked.
func TestExecuteReactionFailsWithoutSubscription(t *testing.T) {
	api, calls := chatService(t)
	store := subscriptions(map[subscriptionKey]connectors.Subscription{
		{stranger, "github"}: {State: "active", Access: secret.New("stranger-github")},
	})

	wantFailure(t, executeAs(t, subscribedRouter(t, api.URL, store), stranger, "chat.whoami"), connectorsapi.ReactionErrorCodeForbidden)
	if calls.Load() != 0 {
		t.Error("the service was called without a Subscription")
	}
}

// A Subscription to reconnect holds the run without any call to the service
// (ADR 0013), and is not paused again.
func TestExecuteReactionHoldsTheRunOfASubscriptionToReconnect(t *testing.T) {
	api, calls := chatService(t)
	store := subscriptions(map[subscriptionKey]connectors.Subscription{
		{owner, "chat"}: {State: "needs_reconnect", Access: secret.New("owner-chat")},
	})

	wantFailure(t, executeAs(t, subscribedRouter(t, api.URL, store), owner, "chat.whoami"), connectorsapi.ReactionErrorCodeTokenRejected)
	if calls.Load() != 0 {
		t.Error("the service was called with a Subscription to reconnect")
	}
	if len(store.paused) != 0 {
		t.Errorf("paused %v, want nothing: the Subscription already waits", store.paused)
	}
}

// A token that the service refuses pauses the Subscription it came from.
func TestExecuteReactionPausesTheSubscriptionOfARefusedToken(t *testing.T) {
	api, _ := chatService(t)
	revoked := connectors.Subscription{State: "active", Access: secret.New("revoked"), Account: "owner-server"}
	store := subscriptions(map[subscriptionKey]connectors.Subscription{{owner, "chat"}: revoked})

	wantFailure(t, executeAs(t, subscribedRouter(t, api.URL, store), owner, "chat.whoami"), connectorsapi.ReactionErrorCodeTokenRejected)
	if len(store.paused) != 1 || store.paused[0].subscriptionKey != (subscriptionKey{owner, "chat"}) ||
		store.paused[0].seen.Access.Reveal() != "revoked" || store.paused[0].seen.Account != "owner-server" {
		t.Fatalf("paused %+v, want the Subscription of owner to chat, as it was read", store.paused)
	}
}

// A pause that the database refuses is an error of the connectors: the
// worker gets a 500, sees connectors_unavailable and tries again, and the
// text of the error is not answered.
func TestExecuteReactionAnswersAPauseThatFails(t *testing.T) {
	api, _ := chatService(t)
	store := subscriptions(map[subscriptionKey]connectors.Subscription{
		{owner, "chat"}: {State: "active", Access: secret.New("revoked")},
	})
	store.pauseFailure = errors.New("dial tcp db:5432: secret-canary")

	rec := executeAs(t, subscribedRouter(t, api.URL, store), owner, "chat.whoami")
	wantError(t, rec, http.StatusInternalServerError, connectorsapi.InternalErrorCodeInternalError)
	if strings.Contains(rec.Body.String(), "secret-canary") {
		t.Errorf("answered %s, want no text of the error", rec.Body)
	}
}

// A database that cannot be read is an error of the connectors, never a
// failure of the node, and its text is not answered.
func TestExecuteReactionAnswersAnUnreadableStore(t *testing.T) {
	api, calls := chatService(t)
	store := &fakeStore{failure: errors.New("dial tcp db:5432: secret-canary")}

	rec := executeAs(t, subscribedRouter(t, api.URL, store), owner, "chat.whoami")
	wantError(t, rec, http.StatusInternalServerError, connectorsapi.InternalErrorCodeInternalError)
	if strings.Contains(rec.Body.String(), "secret-canary") || calls.Load() != 0 {
		t.Errorf("answered %s after %d calls, want neither the error nor a call", rec.Body, calls.Load())
	}
}

// An unknown node type reads no Subscription.
func TestExecuteReactionReadsNoSubscriptionForAnUnknownType(t *testing.T) {
	api, _ := chatService(t)
	store := subscriptions(nil)

	wantFailure(t, executeAs(t, subscribedRouter(t, api.URL, store), owner, "chat.unknown"), connectorsapi.ReactionErrorCodeUnknownNodeType)
	if len(store.found) != 0 {
		t.Errorf("read %v, want no Subscription", store.found)
	}
}
