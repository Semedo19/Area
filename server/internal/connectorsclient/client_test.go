package connectorsclient_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/connectorsclient"
	"area/server/internal/node"
	"area/server/internal/secret"
)

// Tokens of the three callers in these tests (ADR 0022).
const (
	apiToken       = "api-token-0000000000000000000000000000"
	schedulerToken = "scheduler-token-111111111111111111111"
	workerToken    = "worker-token-2222222222222222222222222"
)

// connectorsServer serves the real internal API of the connectors.
func connectorsServer(t *testing.T) *httptest.Server {
	t.Helper()
	callers := connectors.NewCallers(config.CallerTokens{
		API: secret.New(apiToken), Scheduler: secret.New(schedulerToken), Worker: secret.New(workerToken),
	})
	logger := slog.New(slog.DiscardHandler)
	server := httptest.NewServer(connectors.NewRouter(callers,
		connectors.NewServer(testRegistry(), nil, nil, nil, http.DefaultClient, logger), logger))
	t.Cleanup(server.Close)
	return server
}

func client(t *testing.T, url, token string) *connectorsclient.Client {
	t.Helper()
	c, err := connectorsclient.New(config.ConnectorsClient{URL: url + connectors.BaseURL, Token: secret.New(token)})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestClientReachesTheConnectors(t *testing.T) {
	server := connectorsServer(t)

	if err := client(t, server.URL, apiToken).Health(context.Background()); err != nil {
		t.Fatalf("Health with the token of the API: %v", err)
	}
}

func TestClientReportsARefusal(t *testing.T) {
	server := connectorsServer(t)
	tests := []struct {
		name, token, want string
	}{
		{"caller not allowed", schedulerToken, "HTTP 403 caller_not_allowed"},
		{"unknown token", "unknown-token-33333333333333333333333", "HTTP 401 unauthenticated"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := client(t, server.URL, tt.token).Health(context.Background())

			if !errors.Is(err, connectorsclient.ErrRefused) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Health() = %v, want ErrRefused with %q", err, tt.want)
			}
			if strings.Contains(err.Error(), tt.token) {
				t.Fatalf("error %q quotes the token", err)
			}
		})
	}
}

func TestClientReportsUnreachableConnectors(t *testing.T) {
	server := connectorsServer(t)
	url := server.URL
	server.Close()

	err := client(t, url, apiToken).Health(context.Background())

	if err == nil || errors.Is(err, connectorsclient.ErrRefused) || !strings.Contains(err.Error(), "reach the connectors") {
		t.Fatalf("Health() = %v, want an error that the connectors are unreachable", err)
	}
}

func text(s string) node.Text { return node.Text{"en": s, "fr": s} }

// postNode is a REAction that succeeds, or fails as its "outcome" param says.
type postNode struct{}

func (postNode) Spec() node.Spec {
	return node.Spec{
		ID: "chat.post", Name: text("Post"), Description: text("Post"),
		Params:  []node.Param{{ID: "outcome", Type: node.TypeString, Required: true, Name: text("outcome"), Description: text("outcome")}},
		Outputs: []node.Output{{ID: "url", Type: node.TypeString, Name: text("url")}},
	}
}

func (postNode) Validate(node.Values) []node.ParamError { return nil }

func (postNode) Execute(_ context.Context, in node.ExecInput) (node.Values, error) {
	if in.Params["outcome"] == "ok" {
		return node.Values{"url": "https://chat.test/1"}, nil
	}
	return nil, node.Temporary(node.CodeRateLimited, "the service answered 429")
}

// pingedAction is an Action that finds a valid item and one without an
// id, or fails, as its "outcome" param says.
type pingedAction struct{}

func (pingedAction) Spec() node.Spec {
	return node.Spec{
		ID: "chat.pinged", Name: text("Pinged"), Description: text("Pinged"),
		Params:  []node.Param{{ID: "outcome", Type: node.TypeString, Required: true, Name: text("outcome"), Description: text("outcome")}},
		Outputs: []node.Output{{ID: "text", Type: node.TypeString, Name: text("text")}},
	}
}

func (pingedAction) Validate(node.Values) []node.ParamError { return nil }

func (pingedAction) Poll(_ context.Context, in node.PollInput) ([]node.Occurrence, error) {
	if in.Params["outcome"] != "ok" {
		return nil, node.Temporary(node.CodeServiceUnavailable, "the service answered 503")
	}
	return []node.Occurrence{
		{ID: "m-1", At: in.Since, Outputs: node.Values{"text": "hello"}},
		{At: in.Since, Outputs: node.Values{"text": "no id"}},
	}, nil
}

func testRegistry() *node.Registry {
	reg, err := node.NewRegistry(node.Service{
		Spec:      node.ServiceSpec{ID: "chat", Name: text("Chat"), Description: text("Chat"), Subscription: node.SubscriptionOAuth2},
		Actions:   []node.Action{pingedAction{}},
		Reactions: []node.Reaction{postNode{}},
	})
	if err != nil {
		panic(err)
	}
	return reg
}

func reaction(outcome string) connectorsclient.Reaction {
	return connectorsclient.Reaction{
		RunID: uuid.New(), NodeID: "node_2", UserID: uuid.New(), NodeType: "chat.post",
		Params: map[string]any{"outcome": outcome},
	}
}

func TestClientExecutesAReaction(t *testing.T) {
	server := connectorsServer(t)

	out, err := client(t, server.URL, workerToken).ExecuteReaction(context.Background(), reaction("ok"))

	if err != nil || out["url"] != "https://chat.test/1" {
		t.Fatalf("ExecuteReaction() = %v, %v, want the url", out, err)
	}
}

// The failure of the node comes back as the *node.Error its connector
// classified, for the worker to record.
func TestClientReturnsTheFailureOfTheNode(t *testing.T) {
	server := connectorsServer(t)

	_, err := client(t, server.URL, workerToken).ExecuteReaction(context.Background(), reaction("rate_limited"))

	var failure *node.Error
	if !errors.As(err, &failure) || failure.Code != node.CodeRateLimited || !failure.Retryable {
		t.Fatalf("ExecuteReaction() = %v, want the temporary rate_limited failure", err)
	}
}

// A refusal of the connectors is a wrong configuration of the caller, not a
// failure of the node.
func TestClientReportsARefusedExecution(t *testing.T) {
	server := connectorsServer(t)

	_, err := client(t, server.URL, schedulerToken).ExecuteReaction(context.Background(), reaction("ok"))

	if !errors.Is(err, connectorsclient.ErrRefused) || errors.As(err, new(*node.Error)) {
		t.Fatalf("ExecuteReaction() = %v, want ErrRefused", err)
	}
}

func TestClientReportsUnreachableConnectorsOnExecution(t *testing.T) {
	server := connectorsServer(t)
	url := server.URL
	server.Close()

	_, err := client(t, url, workerToken).ExecuteReaction(context.Background(), reaction("ok"))

	if err == nil || errors.As(err, new(*node.Error)) || !strings.Contains(err.Error(), "reach the connectors") {
		t.Fatalf("ExecuteReaction() = %v, want an error that the connectors are unreachable", err)
	}
}

func poll(outcome string) connectorsclient.Poll {
	return connectorsclient.Poll{
		WatchID: uuid.New(), UserID: uuid.New(), NodeType: "chat.pinged",
		Params: map[string]any{"outcome": outcome}, Since: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC),
	}
}

// The valid items and the ones left out come back apart, for the scheduler
// to record the first and log the others.
func TestClientPollsAnAction(t *testing.T) {
	server := connectorsServer(t)
	p := poll("ok")

	result, err := client(t, server.URL, schedulerToken).PollAction(context.Background(), p)

	if err != nil {
		t.Fatalf("PollAction() error = %v", err)
	}
	if len(result.Occurrences) != 1 || result.Occurrences[0].ID != "m-1" ||
		!result.Occurrences[0].At.Equal(p.Since) || result.Occurrences[0].Outputs["text"] != "hello" {
		t.Errorf("occurrences = %+v, want m-1 at since", result.Occurrences)
	}
	if len(result.Rejected) != 1 || result.Rejected[0].Index != 1 {
		t.Errorf("rejected = %+v, want the item without an id", result.Rejected)
	}
}

// The failure of the Action comes back as the *node.Error its connector
// classified.
func TestClientReturnsTheFailureOfTheAction(t *testing.T) {
	server := connectorsServer(t)

	_, err := client(t, server.URL, schedulerToken).PollAction(context.Background(), poll("down"))

	var failure *node.Error
	if !errors.As(err, &failure) || failure.Code != node.CodeServiceUnavailable || !failure.Retryable {
		t.Fatalf("PollAction() = %v, want the temporary service_unavailable failure", err)
	}
}

// Only the scheduler polls: another caller is refused, which is not a
// failure of the Action.
func TestClientReportsARefusedPoll(t *testing.T) {
	server := connectorsServer(t)

	_, err := client(t, server.URL, workerToken).PollAction(context.Background(), poll("ok"))

	if !errors.Is(err, connectorsclient.ErrRefused) || errors.As(err, new(*node.Error)) {
		t.Fatalf("PollAction() = %v, want ErrRefused", err)
	}
}
