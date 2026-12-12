package connectors_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"area/server/internal/generated/connectorsapi"
	"area/server/internal/node"
)

func text(s string) node.Text { return node.Text{"en": s, "fr": s} }

// postNode is a REAction whose outcome its "outcome" param picks.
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
	switch in.Params["outcome"] {
	case "ok":
		return node.Values{"url": "https://chat.test/1"}, nil
	case "forbidden":
		return nil, node.Permanent(node.CodeForbidden, "the service answered 403")
	case "rate_limited":
		return nil, node.Temporary(node.CodeRateLimited, "the service answered 429")
	case "made_up":
		return nil, node.Permanent("made_up", "a code outside the closed list")
	case "bad_output":
		return node.Values{"url": 42}, nil
	default:
		// Not classified, and quoting a URL with a secret.
		return nil, errors.New("dial tcp https://chat.test/hook?token=secret-canary: connection refused")
	}
}

func testRegistry() *node.Registry {
	reg, err := node.NewRegistry(node.Service{
		Spec:      node.ServiceSpec{ID: "chat", Name: text("Chat"), Description: text("Chat"), Subscription: node.SubscriptionOAuth2},
		Reactions: []node.Reaction{postNode{}},
	})
	if err != nil {
		panic(err)
	}
	return reg
}

// execute calls POST /internal/reactions/execute with this token and body.
func execute(t *testing.T, token string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/reactions/execute", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	testRouter().ServeHTTP(rec, req)
	return rec
}

func reactionBody(nodeType, outcome string) string {
	b, _ := json.Marshal(map[string]any{
		"run_id": "00000000-0000-0000-0000-00000000000a", "node_id": "node_2",
		"user_id": "00000000-0000-0000-0000-000000000001", "node_type": nodeType,
		"params": map[string]any{"outcome": outcome},
	})
	return string(b)
}

func TestExecuteReactionReturnsThePublishedKeys(t *testing.T) {
	rec := execute(t, workerToken, reactionBody("chat.post", "ok"))

	var body connectorsapi.ReactionResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Outputs["url"] != "https://chat.test/1" {
		t.Fatalf("got %d %s, want 200 with the url", rec.Code, rec.Body)
	}
}

// A failed node is an answer of the operation: 422 with the code its
// connector chose, for the worker to record (ADR 0013).
func TestExecuteReactionAnswersTheClassifiedFailure(t *testing.T) {
	tests := []struct {
		name, nodeType, outcome string
		code                    connectorsapi.ReactionErrorCode
		retryable               bool
	}{
		{"permanent", "chat.post", "forbidden", connectorsapi.Forbidden, false},
		{"temporary", "chat.post", "rate_limited", connectorsapi.RateLimited, true},
		{"unknown node type", "chat.unknown", "ok", connectorsapi.UnknownNodeType, false},
		{"output against the declaration", "chat.post", "bad_output", connectorsapi.InvalidResponse, false},
		{"params against the declaration", "chat.post", "", connectorsapi.InvalidParams, false},
		// Classified from the error alone, never with its text.
		{"not classified by the node", "chat.post", "raw", connectorsapi.NetworkError, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := reactionBody(tt.nodeType, tt.outcome)
			if tt.outcome == "" {
				body = strings.Replace(body, `{"outcome":""}`, `{}`, 1)
			}
			rec := execute(t, workerToken, body)

			var failure connectorsapi.ReactionFailure
			if rec.Code != http.StatusUnprocessableEntity || json.Unmarshal(rec.Body.Bytes(), &failure) != nil ||
				failure.Code != tt.code || failure.Retryable != tt.retryable {
				t.Fatalf("got %d %s, want 422 %s (retryable %t)", rec.Code, rec.Body, tt.code, tt.retryable)
			}
			if strings.Contains(rec.Body.String(), "secret-canary") {
				t.Errorf("the answer quotes the error of the node: %s", rec.Body)
			}
		})
	}
}

// A code outside the closed list is a bug of a connector: never passed on.
func TestExecuteReactionRefusesACodeOutsideTheList(t *testing.T) {
	wantError(t, execute(t, workerToken, reactionBody("chat.post", "made_up")),
		http.StatusInternalServerError, connectorsapi.InternalErrorCodeInternalError)
}

func TestExecuteReactionRefusesABodyItCannotRead(t *testing.T) {
	rec := execute(t, workerToken, `{"node_type": `)
	wantError(t, rec, http.StatusBadRequest, connectorsapi.InternalErrorCodeInvalidRequest)
}

// Only the worker executes REActions (ADR 0022).
func TestExecuteReactionIsForTheWorkerOnly(t *testing.T) {
	for _, token := range []string{apiToken, schedulerToken} {
		wantError(t, execute(t, token, reactionBody("chat.post", "ok")),
			http.StatusForbidden, connectorsapi.InternalErrorCodeCallerNotAllowed)
	}
}

// ReactionErrorCode is the part of StepErrorCode, in the public contract,
// that a connector may choose: a code outside it could not be recorded.
func TestReactionErrorCodesAreStepErrorCodes(t *testing.T) {
	enum := func(file, schema string) []string {
		t.Helper()
		contract, err := openapi3.NewLoader().LoadFromFile(file)
		if err != nil {
			t.Fatalf("load %s: %v", file, err)
		}
		ref, ok := contract.Components.Schemas[schema]
		if !ok {
			t.Fatalf("%s has no schema %s", file, schema)
		}
		var out []string
		for _, v := range ref.Value.Enum {
			out = append(out, v.(string))
		}
		return out
	}
	step := enum("../../../contracts/openapi.yaml", "StepErrorCode")
	for _, code := range enum("../../contracts/connectors.yaml", "ReactionErrorCode") {
		if !slices.Contains(step, code) {
			t.Errorf("ReactionErrorCode %s is not a StepErrorCode of the public contract", code)
		}
	}
}
