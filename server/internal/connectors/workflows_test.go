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

// pin is a REAction whose parameters are not text: only a lone key path of
// their own type fits them.
type pin struct{}

func (pin) Spec() node.Spec {
	return node.Spec{
		ID: "chat.pin", Name: text("Pin"), Description: text("Pin"),
		Params: []node.Param{
			{ID: "rank", Type: node.TypeNumber, Required: true, Name: text("r"), Description: text("r")},
			{ID: "tags", Type: node.TypeStringList, Name: text("t"), Description: text("t")},
		},
		Outputs: []node.Output{{ID: "position", Type: node.TypeNumber, Name: text("position")}},
	}
}

func (pin) Validate(node.Values) []node.ParamError { return nil }

func (pin) Execute(context.Context, node.ExecInput) (node.Values, error) { return nil, nil }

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
			Reactions: []node.Reaction{postNode{}, react{}, pin{}, legacy{}},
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
		// A key that no visible node declares is reported, and the rest of the
		// comparison, which depends on its type, is not checked.
		{"left reads a node of a branch", "{{ node_3.id }}", "greater_than", right("x"),
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownNode, "node_2.params.left", map[string]string{"ref": "node_3.id"}}}},
		{"left reads the condition", "{{ node_2.id }}", "is_not_empty", "",
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownNode, "node_2.params.left", map[string]string{"ref": "node_2.id"}}}},
		{"left reads an undeclared key", "{{ trigger.nope }}", "greater_than", right("x"),
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownKey, "node_2.params.left", map[string]string{"ref": "trigger.nope"}}}},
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

// readers is a workflow whose nodes read each other (ADR 0007): the trigger,
// node_1 and node_2 on the main chain, the condition node_3, node_4 and node_5
// in its then branch, node_6 in its else branch. A node takes the params that
// params gives for its id, or valid ones.
func readers(params map[string]string) string {
	p := func(id, valid string) string {
		if given, ok := params[id]; ok {
			return given
		}
		return valid
	}
	return `{
		"trigger": {"type": "chat.mentioned", "params": ` + p("trigger", `{"channel": "c"}`) + `},
		"reactions": [
			{"id": "node_1", "type": "chat.post", "params": ` + p("node_1", `{"outcome": "ok"}`) + `},
			{"id": "node_2", "type": "chat.pin", "params": ` + p("node_2", `{"rank": 1}`) + `}],
		"condition": {"id": "node_3", "params": {"left": "{{ trigger.text }}", "operator": "is_not_empty"},
			"then_reactions": [
				{"id": "node_4", "type": "chat.pin", "params": ` + p("node_4", `{"rank": 1}`) + `},
				{"id": "node_5", "type": "chat.post", "params": ` + p("node_5", `{"outcome": "ok"}`) + `}],
			"else_reactions": [{"id": "node_6", "type": "chat.post", "params": ` + p("node_6", `{"outcome": "ok"}`) + `}]},
		"accepted_deprecated_types": []
	}`
}

func TestValidateWorkflowChecksTheKeyPaths(t *testing.T) {
	ref := func(r string) map[string]string { return map[string]string{"ref": r} }
	tests := []struct {
		name, node, params string
		want               []problem
	}{
		{"a text reads every visible node, whatever the type of the key", "node_5",
			`{"outcome": "{{ trigger.tags }} {{ node_1.url }} {{ node_2.position }} {{node_4.position}}"}`, nil},
		{"a lone key path has the type of its parameter", "node_4",
			`{"rank": "{{ node_2.position }}", "tags": "{{ trigger.tags }}"}`, nil},
		{"an undeclared key", "node_5", `{"outcome": "Pinned at {{ node_2.inconnu }}"}`,
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownKey, "node_5.params.outcome", ref("node_2.inconnu")}}},
		{"a node that does not exist", "node_1", `{"outcome": "{{ node_9.url }}"}`,
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownNode, "node_1.params.outcome", ref("node_9.url")}}},
		{"a node after it", "node_1", `{"outcome": "{{ node_2.position }}"}`,
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownNode, "node_1.params.outcome", ref("node_2.position")}}},
		{"itself", "node_2", `{"rank": "{{ node_2.position }}"}`,
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownNode, "node_2.params.rank", ref("node_2.position")}}},
		{"the trigger reads no node", "trigger", `{"channel": "{{ trigger.text }}"}`,
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownNode, "trigger.params.channel", ref("trigger.text")}}},
		{"the main chain does not read a branch", "node_2", `{"rank": "{{ node_4.position }}"}`,
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownNode, "node_2.params.rank", ref("node_4.position")}}},
		{"a branch does not read the other one", "node_6", `{"outcome": "{{ node_4.position }}"}`,
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownNode, "node_6.params.outcome", ref("node_4.position")}}},
		{"the condition publishes nothing", "node_5", `{"outcome": "{{ node_3.left }}"}`,
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownNode, "node_5.params.outcome", ref("node_3.left")}}},
		{"a lone key path of another type", "node_4", `{"rank": "{{ trigger.text }}", "tags": "{{ node_1.url }}"}`,
			[]problem{
				{connectorsapi.WorkflowProblemCodeKeyTypeMismatch, "node_4.params.rank", map[string]string{"ref": "trigger.text", "type": "number"}},
				{connectorsapi.WorkflowProblemCodeKeyTypeMismatch, "node_4.params.tags", map[string]string{"ref": "node_1.url", "type": "string_list"}},
			}},
		{"each key path of a text once, in order", "node_5", `{"outcome": "{{ trigger.nope }} {{ node_9.url }} {{trigger.nope}}"}`,
			[]problem{
				{connectorsapi.WorkflowProblemCodeUnknownKey, "node_5.params.outcome", ref("trigger.nope")},
				{connectorsapi.WorkflowProblemCodeUnknownNode, "node_5.params.outcome", ref("node_9.url")},
			}},
		// Text that is not a well-formed key path is text (ADR 0007).
		{"malformed key paths in a text", "node_5", `{"outcome": "{{ node_9 }} {{ Node_9.url }} {{ node_9.url.size }}"}`, nil},
		{"text around a key path outside a text parameter", "node_4", `{"rank": "#{{ node_9.position }}"}`,
			[]problem{{connectorsapi.WorkflowProblemCodeParamTypeMismatch, "node_4.params.rank", map[string]string{"type": "number"}}}},
		{"braces inside the items of a list", "node_4", `{"rank": 1, "tags": ["{{ node_9.url }}"]}`, nil},
		{"a parameter the type does not declare", "node_5", `{"outcome": "ok", "extra": "{{ node_9.url }}"}`,
			[]problem{{connectorsapi.WorkflowProblemCodeUnknownParam, "node_5.params.extra", nil}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answer := validate(t, readers(map[string]string{tt.node: tt.params}))

			wantProblems(t, answer, tt.want...)
		})
	}
}

// A node whose type the catalogue does not have is visible, but its keys are
// unknown: unknown_node_type is its only problem, and nothing that reads it
// is reported. Its own parameters have no declared type, and are not read.
func TestValidateWorkflowDoesNotCheckTheKeysOfAnUnknownType(t *testing.T) {
	answer := validate(t, `{
		"trigger": {"type": "chat.gone", "params": {"channel": "{{ node_9.url }}"}},
		"reactions": [{"id": "node_1", "type": "chat.post", "params": {"outcome": "{{ trigger.text }} {{ node_9.url }}"}}],
		"condition": {"id": "node_2", "params": {"left": "{{ trigger.text }}", "operator": "greater_than", "right": "x"},
			"then_reactions": [{"id": "node_3", "type": "notes.write", "params": {}}], "else_reactions": []},
		"accepted_deprecated_types": []
	}`)

	wantProblems(t, answer,
		problem{connectorsapi.WorkflowProblemCodeUnknownNodeType, "trigger.type", nil},
		problem{connectorsapi.WorkflowProblemCodeUnknownNode, "node_1.params.outcome", map[string]string{"ref": "node_9.url"}})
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

// A repeated id keeps its first node: the nodes after it read that one, never
// a later node of the same id. duplicate_node_id, which the API checks,
// already refuses such a workflow.
func TestValidateWorkflowReadsTheFirstNodeOfARepeatedId(t *testing.T) {
	answer := validate(t, `{
		"trigger": {"type": "chat.mentioned", "params": {"channel": "c"}},
		"reactions": [{"id": "node_1", "type": "chat.pin", "params": {"rank": 1}},
			{"id": "node_1", "type": "chat.post", "params": {"outcome": "{{ node_1.position }}"}},
			{"id": "node_2", "type": "chat.post", "params": {"outcome": "{{ node_1.url }}"}}],
		"accepted_deprecated_types": []
	}`)

	// The second node_1 reads the first one, a pin. node_2 does not see the
	// url of the second node_1.
	wantProblems(t, answer,
		problem{connectorsapi.WorkflowProblemCodeUnknownKey, "node_2.params.outcome", map[string]string{"ref": "node_1.url"}})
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
