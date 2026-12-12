package connectors_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/node"
	"area/server/internal/secret"
)

// validateWorkflow checks a workflow against the catalogue for the API
// (ADR 0023): here, an AREA of the chat service of testRegistry.
var validateWorkflow = operation{"ValidateWorkflow", http.MethodPost, "/internal/workflows/validate",
	`{"trigger":{"type":"chat.mentioned","params":{}},` +
		`"reactions":[{"id":"node_1","type":"chat.post","params":{"outcome":"ok"}}],` +
		`"accepted_deprecated_types":[]}`}

// mentioned is the Action of the workflows of these tests. It publishes a key
// of each type that a condition compares.
type mentioned struct{}

func (mentioned) Spec() node.Spec {
	return node.Spec{
		ID: "chat.mentioned", Name: text("Mentioned"), Description: text("Mentioned"),
		Params: []node.Param{{ID: "channel", Type: node.TypeString, Required: true, Name: text("c"), Description: text("c")}},
		Outputs: []node.Output{
			{ID: "text", Type: node.TypeString, Name: text("text")},
			{ID: "tags", Type: node.TypeStringList, Name: text("tags")},
			{ID: "count", Type: node.TypeNumber, Name: text("count")},
		},
	}
}

func (mentioned) Validate(node.Values) []node.ParamError { return nil }

func (mentioned) Poll(context.Context, node.PollInput) ([]node.Occurrence, error) { return nil, nil }

// react is a REAction with a rule of its own: only a few emojis.
type react struct{}

func (react) Spec() node.Spec {
	return node.Spec{
		ID: "chat.react", Name: text("React"), Description: text("React"),
		Params:  []node.Param{{ID: "emoji", Type: node.TypeString, Required: true, Name: text("e"), Description: text("e")}},
		Outputs: []node.Output{{ID: "id", Type: node.TypeString, Name: text("id")}},
	}
}

func (react) Validate(params node.Values) []node.ParamError {
	if emoji, ok := params["emoji"].(string); ok && emoji != "+1" {
		return []node.ParamError{{Param: "emoji", Reason: "only +1 is allowed"}}
	}
	return nil
}

func (react) Execute(context.Context, node.ExecInput) (node.Values, error) { return nil, nil }

// legacy is a deprecated REAction (ADR 0012).
type legacy struct{}

func (legacy) Spec() node.Spec {
	return node.Spec{ID: "chat.legacy", Name: text("Legacy"), Description: text("Legacy"), Deprecated: true}
}

func (legacy) Validate(node.Values) []node.ParamError { return nil }

func (legacy) Execute(context.Context, node.ExecInput) (node.Values, error) { return nil, nil }

// note is the REAction of a service that needs no Subscription.
type note struct{}

func (note) Spec() node.Spec {
	return node.Spec{ID: "notes.write", Name: text("Write"), Description: text("Write")}
}

func (note) Validate(node.Values) []node.ParamError { return nil }

func (note) Execute(context.Context, node.ExecInput) (node.Values, error) { return nil, nil }

func workflowRegistry() *node.Registry {
	reg, err := node.NewRegistry(
		node.Service{
			Spec:      node.ServiceSpec{ID: "chat", Name: text("Chat"), Description: text("Chat"), Subscription: node.SubscriptionOAuth2},
			Actions:   []node.Action{mentioned{}},
			Reactions: []node.Reaction{postNode{}, react{}, legacy{}},
		},
		node.Service{
			Spec:      node.ServiceSpec{ID: "notes", Name: text("Notes"), Description: text("Notes"), Subscription: node.SubscriptionNone},
			Reactions: []node.Reaction{note{}},
		},
	)
	if err != nil {
		panic(err)
	}
	return reg
}

// validate calls validateWorkflow as the API, on the catalogue of
// workflowRegistry, and decodes its answer.
func validate(t *testing.T, body string) connectorsapi.WorkflowValidation {
	t.Helper()
	callers := connectors.NewCallers(config.CallerTokens{
		API: secret.New(apiToken), Scheduler: secret.New(schedulerToken), Worker: secret.New(workerToken),
	})
	logger := slog.New(slog.DiscardHandler)
	router := connectors.NewRouter(callers,
		connectors.NewServer(workflowRegistry(), nil, nil, nil, http.DefaultClient, logger), logger)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/workflows/validate", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var answer connectorsapi.WorkflowValidation
	raw, _ := io.ReadAll(rec.Body)
	if rec.Code != http.StatusOK || json.Unmarshal(raw, &answer) != nil {
		t.Fatalf("got %d %s, want 200 with a validation", rec.Code, raw)
	}
	if answer.Problems == nil || answer.NodeSubscriptions == nil {
		t.Fatalf("got %s, want both lists, even empty", raw)
	}
	return answer
}

// problem is a problem as a test expects it.
type problem struct {
	code connectorsapi.WorkflowProblemCode
	path string
	args map[string]string
}

func problemsOf(answer connectorsapi.WorkflowValidation) []problem {
	out := make([]problem, 0, len(answer.Problems))
	for _, p := range answer.Problems {
		var args map[string]string
		if p.Args != nil {
			args = *p.Args
		}
		out = append(out, problem{p.Code, p.Path, args})
	}
	return out
}

func wantProblems(t *testing.T, answer connectorsapi.WorkflowValidation, want ...problem) {
	t.Helper()
	got := problemsOf(answer)
	equal := func(a, b problem) bool {
		return a.code == b.code && a.path == b.path && maps.Equal(a.args, b.args)
	}
	if !slices.EqualFunc(got, want, equal) {
		t.Fatalf("problems = %v, want %v", got, want)
	}
}

// mvp is the shape of the MVP workflow (ADR 0007) on the catalogue of these
// tests: a trigger, a condition and its two branches.
const mvp = `{
	"trigger": {"type": "chat.mentioned", "params": {"channel": "general"}},
	"reactions": [],
	"condition": {"id": "node_1", "params": {"left": "{{ trigger.tags }}", "operator": "contains", "right": "bug"},
		"then_reactions": [
			{"id": "node_2", "type": "chat.post", "params": {"outcome": "{{ trigger.text }}"}},
			{"id": "node_3", "type": "notes.write", "params": {}}],
		"else_reactions": [{"id": "node_4", "type": "chat.react", "params": {"emoji": "+1"}}]},
	"accepted_deprecated_types": []
}`

func TestValidateWorkflowAcceptsAValidWorkflow(t *testing.T) {
	answer := validate(t, mvp)

	wantProblems(t, answer)
	// The notes service needs no Subscription: node_3 is not listed.
	want := []connectorsapi.NodeSubscription{{Node: "trigger", Service: "chat"}, {Node: "node_2", Service: "chat"}, {Node: "node_4", Service: "chat"}}
	if !slices.Equal(answer.NodeSubscriptions, want) {
		t.Fatalf("node_subscriptions = %v, want %v", answer.NodeSubscriptions, want)
	}
}

func TestValidateWorkflowChecksTheTypeOfEachNode(t *testing.T) {
	answer := validate(t, `{
		"trigger": {"type": "chat.post", "params": {}},
		"reactions": [{"id": "node_1", "type": "chat.mentioned", "params": {}}, {"id": "node_2", "type": "chat.gone", "params": {}}],
		"accepted_deprecated_types": []
	}`)

	// An Action is no REAction, and the other way round.
	wantProblems(t, answer,
		problem{connectorsapi.WorkflowProblemCodeUnknownNodeType, "trigger.type", nil},
		problem{connectorsapi.WorkflowProblemCodeUnknownNodeType, "node_1.type", nil},
		problem{connectorsapi.WorkflowProblemCodeUnknownNodeType, "node_2.type", nil})
	if len(answer.NodeSubscriptions) != 0 {
		t.Fatalf("node_subscriptions = %v, want none for unknown types", answer.NodeSubscriptions)
	}
}

func TestValidateWorkflowRefusesADeprecatedTypeUnlessAccepted(t *testing.T) {
	body := func(accepted string) string {
		return `{"trigger": {"type": "chat.mentioned", "params": {"channel": "c"}},
			"reactions": [{"id": "node_1", "type": "chat.legacy", "params": {}}],
			"accepted_deprecated_types": [` + accepted + `]}`
	}

	wantProblems(t, validate(t, body("")),
		problem{connectorsapi.WorkflowProblemCodeDeprecatedNodeType, "node_1.type", map[string]string{"type": "chat.legacy"}})
	wantProblems(t, validate(t, body(`"chat.legacy"`)))
}

func TestValidateWorkflowChecksTheParameters(t *testing.T) {
	answer := validate(t, `{
		"trigger": {"type": "chat.mentioned", "params": {"channel": 3, "extra": "x"}},
		"reactions": [{"id": "node_1", "type": "chat.post", "params": {}}, {"id": "node_2", "type": "chat.react", "params": {"emoji": "heart"}}],
		"accepted_deprecated_types": []
	}`)

	wantProblems(t, answer,
		problem{connectorsapi.WorkflowProblemCodeUnknownParam, "trigger.params.extra", nil},
		problem{connectorsapi.WorkflowProblemCodeParamTypeMismatch, "trigger.params.channel", map[string]string{"type": "string"}},
		problem{connectorsapi.WorkflowProblemCodeMissingParam, "node_1.params.outcome", nil},
		problem{connectorsapi.WorkflowProblemCodeInvalidParamValue, "node_2.params.emoji", map[string]string{"reason": "only +1 is allowed"}})
}

func TestValidateWorkflowChecksTheCondition(t *testing.T) {
	right := func(v string) string { return `, "right": "` + v + `"` }
	tests := []struct {
		name, left, operator, right string
		want                        []problem
	}{
		{"valid", "{{ trigger.count }}", "greater_than", right("2"), nil},
		{"left is not a lone key path", "tag {{ trigger.tags }}", "contains", right("bug"),
			[]problem{{connectorsapi.WorkflowProblemCodeInvalidKeyPath, "node_2.params.left", map[string]string{"ref": "tag {{ trigger.tags }}"}}}},
		{"operator of another type", "{{ trigger.tags }}", "greater_than", right("1"),
			[]problem{{connectorsapi.WorkflowProblemCodeOperatorTypeMismatch, "node_2.params.operator", map[string]string{"type": "string_list"}}}},
		{"missing operand", "{{ trigger.text }}", "equals", "",
			[]problem{{connectorsapi.WorkflowProblemCodeMissingOperand, "node_2.params.right", nil}}},
		{"unexpected operand", "{{ trigger.text }}", "is_empty", right(""),
			[]problem{{connectorsapi.WorkflowProblemCodeUnexpectedOperand, "node_2.params.right", nil}}},
		{"operand of another type", "{{ trigger.count }}", "equals", right("three"),
			[]problem{{connectorsapi.WorkflowProblemCodeInvalidOperand, "node_2.params.right", map[string]string{"type": "number"}}}},
		{"left reads a reaction of the main chain", "{{ node_1.id }}", "is_not_empty", "", nil},
		// Until #68, a key that no visible node declares is not reported, and
		// the rest of the comparison is not checked.
		{"left reads a node of a branch", "{{ node_3.id }}", "greater_than", right("x"), nil},
		{"left reads an undeclared key", "{{ trigger.nope }}", "greater_than", right("x"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answer := validate(t, `{
				"trigger": {"type": "chat.mentioned", "params": {"channel": "c"}},
				"reactions": [{"id": "node_1", "type": "chat.react", "params": {"emoji": "+1"}}],
				"condition": {"id": "node_2", "params": {"left": "`+tt.left+`", "operator": "`+tt.operator+`"`+tt.right+`},
					"then_reactions": [{"id": "node_3", "type": "chat.react", "params": {"emoji": "+1"}}], "else_reactions": []},
				"accepted_deprecated_types": []
			}`)

			wantProblems(t, answer, tt.want...)
		})
	}
}

// The structure is the API's to check: a node keeps the id it was sent with,
// even a malformed or repeated one, and is checked like any other.
func TestValidateWorkflowChecksNodesWhateverTheirIds(t *testing.T) {
	answer := validate(t, `{
		"trigger": {"type": "chat.mentioned", "params": {"channel": "c"}},
		"reactions": [{"id": "step", "type": "chat.post", "params": {}}, {"id": "node_1", "type": "chat.post", "params": {}},
			{"id": "node_1", "type": "chat.gone", "params": {}}],
		"accepted_deprecated_types": []
	}`)

	wantProblems(t, answer,
		problem{connectorsapi.WorkflowProblemCodeMissingParam, "step.params.outcome", nil},
		problem{connectorsapi.WorkflowProblemCodeMissingParam, "node_1.params.outcome", nil},
		problem{connectorsapi.WorkflowProblemCodeUnknownNodeType, "node_1.type", nil})
}

// A field missing from the body counts as empty: no 400, the rules say what
// is wrong.
func TestValidateWorkflowReadsAMissingFieldAsEmpty(t *testing.T) {
	answer := validate(t, `{}`)

	wantProblems(t, answer, problem{connectorsapi.WorkflowProblemCodeUnknownNodeType, "trigger.type", nil})
}

// WorkflowProblemCode is the part of ValidationErrorCode, in the public
// contract, that depends on the catalogue: the API returns these codes as
// they are, and a code outside it would break the public contract.
func TestWorkflowProblemCodesAreValidationErrorCodes(t *testing.T) {
	public := contractEnum(t, publicContract, "ValidationErrorCode")
	for _, code := range contractEnum(t, internalContract, "WorkflowProblemCode") {
		if !slices.Contains(public, code) {
			t.Errorf("WorkflowProblemCode %s is not a ValidationErrorCode of the public contract", code)
		}
	}
}
