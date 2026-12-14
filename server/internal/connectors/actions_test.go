package connectors_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"area/server/internal/connectors"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/node"
	"area/server/internal/secret"
)

// These tests run PollAction with the Subscription of the user (#230), as
// calls_test.go does for ExecuteReaction.

// pollAction polls an Action for the scheduler (ADR 0010).
var pollAction = operation{"PollAction", http.MethodPost, "/internal/actions/poll",
	`{"watch_id":"00000000-0000-0000-0000-00000000000b","user_id":"00000000-0000-0000-0000-000000000001",` +
		`"node_type":"chat.seen","params":{},"since":"2026-12-14T00:00:00Z"}`}

var since = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

// seenAction calls the fake service through the client it was given, and
// returns two items: a valid one that publishes what the service saw, and
// one without an id, which the registry rejects.
type seenAction struct{ apiURL string }

func (seenAction) Spec() node.Spec {
	return node.Spec{
		ID: "chat.seen", Name: text("Seen"), Description: text("Seen"),
		Outputs: []node.Output{
			{ID: "auth", Type: node.TypeString, Name: text("auth")},
			{ID: "account", Type: node.TypeString, Name: text("account")},
		},
	}
}

func (seenAction) Validate(node.Values) []node.ParamError { return nil }

func (a seenAction) Poll(ctx context.Context, in node.PollInput) ([]node.Occurrence, error) {
	out, err := whoamiNode(a).Execute(ctx, node.ExecInput{Call: in.Call})
	if err != nil {
		return nil, err
	}
	return []node.Occurrence{
		{ID: "item-1", At: in.Since, Outputs: out},
		{At: in.Since, Outputs: out},
	}, nil
}

// pollAs polls nodeType for user on router, from since.
func pollAs(t *testing.T, router http.Handler, token string, user uuid.UUID, nodeType string) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(map[string]any{
		"watch_id": "00000000-0000-0000-0000-00000000000b", "user_id": user,
		"node_type": nodeType, "params": map[string]any{}, "since": since,
	})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/actions/poll", strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// The Action gets the token and the account of its own user, and since; the
// item that breaks the declaration is listed apart, without holding back the
// valid one.
func TestPollActionGivesTheActionTheSubscriptionOfItsUser(t *testing.T) {
	api, _ := chatService(t)
	store := subscriptions(map[subscriptionKey]connectors.Subscription{
		{owner, "chat"}: {State: "active", Access: secret.New("owner-chat"), Account: "owner-server"},
		{other, "chat"}: {State: "active", Access: secret.New("other-chat"), Account: "other-server"},
	})

	rec := pollAs(t, subscribedRouter(t, api.URL, store), schedulerToken, owner, "chat.seen")
	var body connectorsapi.PollResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("got %d %s, want 200", rec.Code, rec.Body)
	}
	if len(body.Occurrences) != 1 {
		t.Fatalf("got %d occurrences, want 1", len(body.Occurrences))
	}
	occ := body.Occurrences[0]
	if occ.Id != "item-1" || !occ.At.Equal(since) ||
		occ.Outputs["auth"] != "Bearer owner-chat" || occ.Outputs["account"] != "owner-server" {
		t.Errorf("got %+v, want item-1 at %s, seen with the token and the account of owner", occ, since)
	}
	if len(body.Rejected) != 1 || body.Rejected[0].Index != 1 || body.Rejected[0].Id != "" || body.Rejected[0].Reason == "" {
		t.Errorf("rejected %+v, want the item without an id, at index 1", body.Rejected)
	}
}

// Without a Subscription, the poll fails for good, without any call to the
// service.
func TestPollActionFailsWithoutSubscription(t *testing.T) {
	api, calls := chatService(t)
	store := subscriptions(nil)

	wantFailure(t, pollAs(t, subscribedRouter(t, api.URL, store), schedulerToken, owner, "chat.seen"),
		connectorsapi.ReactionErrorCodeForbidden)
	if calls.Load() != 0 {
		t.Error("the service was called without a Subscription")
	}
}

// A token that the service refuses pauses the Subscription it came from: the
// scheduler then stops polling its watches (ADR 0010).
func TestPollActionPausesTheSubscriptionOfARefusedToken(t *testing.T) {
	api, _ := chatService(t)
	store := subscriptions(map[subscriptionKey]connectors.Subscription{
		{owner, "chat"}: {State: "active", Access: secret.New("revoked")},
	})

	wantFailure(t, pollAs(t, subscribedRouter(t, api.URL, store), schedulerToken, owner, "chat.seen"),
		connectorsapi.ReactionErrorCodeTokenRejected)
	if len(store.paused) != 1 || store.paused[0].subscriptionKey != (subscriptionKey{owner, "chat"}) {
		t.Fatalf("paused %+v, want the Subscription of owner to chat", store.paused)
	}
}

// A database that cannot be read is an error of the connectors, and its text
// is not answered.
func TestPollActionAnswersAnUnreadableStore(t *testing.T) {
	api, calls := chatService(t)
	store := &fakeStore{failure: errors.New("dial tcp db:5432: secret-canary")}

	rec := pollAs(t, subscribedRouter(t, api.URL, store), schedulerToken, owner, "chat.seen")
	wantError(t, rec, http.StatusInternalServerError, connectorsapi.InternalErrorCodeInternalError)
	if strings.Contains(rec.Body.String(), "secret-canary") || calls.Load() != 0 {
		t.Errorf("answered %s after %d calls, want neither the error nor a call", rec.Body, calls.Load())
	}
}

// A REAction is not an Action: unknown_node_type, without reading any
// Subscription.
func TestPollActionRefusesAReaction(t *testing.T) {
	api, _ := chatService(t)
	store := subscriptions(nil)

	wantFailure(t, pollAs(t, subscribedRouter(t, api.URL, store), schedulerToken, owner, "chat.whoami"),
		connectorsapi.ReactionErrorCodeUnknownNodeType)
	if len(store.found) != 0 {
		t.Errorf("read %v, want no Subscription", store.found)
	}
}

func TestPollActionIsForTheSchedulerOnly(t *testing.T) {
	for caller, token := range map[string]string{"api": apiToken, "worker": workerToken} {
		t.Run(caller, func(t *testing.T) {
			rec := call(t, pollAction.method, pollAction.path, "Bearer "+token, pollAction.body)

			wantError(t, rec, http.StatusForbidden, connectorsapi.InternalErrorCodeCallerNotAllowed)
		})
	}
}
