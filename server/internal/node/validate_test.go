package node_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"area/server/internal/keypath"
	"area/server/internal/node"
)

func mustRegistry(t *testing.T, services ...node.Service) *node.Registry {
	t.Helper()
	reg, err := node.NewRegistry(services...)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return reg
}

func validComment() map[string]any {
	return map[string]any{"repo": "team/area", "number": float64(12), "text": "Thanks!"}
}

func with(params map[string]any, key string, value any) map[string]any {
	out := make(map[string]any, len(params)+1)
	for k, v := range params {
		out[k] = v
	}
	out[key] = value
	return out
}

func without(params map[string]any, key string) map[string]any {
	out := make(map[string]any, len(params))
	for k, v := range params {
		if k != key {
			out[k] = v
		}
	}
	return out
}

func TestValidateParams(t *testing.T) {
	reg := mustRegistry(t, defaultGithub())
	mismatch := func(param, typ string) node.Problem {
		return node.Problem{Code: node.CodeParamTypeMismatch, Path: "params." + param, Args: map[string]string{"type": typ}}
	}
	tests := []struct {
		name   string
		kind   node.Kind
		typeID string
		params map[string]any
		want   []node.Problem
	}{
		{"valid literals", node.KindReaction, "github.comment_issue", validComment(), nil},
		{"every optional type", node.KindReaction, "github.comment_issue", with(with(with(validComment(),
			"locked", true), "due", "2026-12-14T09:00:00+01:00"), "labels", []any{"bug", "docs"}), nil},
		{"unknown type", node.KindReaction, "github.close_issue", validComment(),
			[]node.Problem{{Code: node.CodeUnknownNodeType, Path: "type"}}},
		{"action used as a reaction", node.KindReaction, "github.issue_opened", map[string]any{"repo": "team/area"},
			[]node.Problem{{Code: node.CodeUnknownNodeType, Path: "type"}}},
		{"unknown params, sorted", node.KindReaction, "github.comment_issue", with(with(validComment(), "zz", 1), "aa", 1),
			[]node.Problem{{Code: node.CodeUnknownParam, Path: "params.aa"}, {Code: node.CodeUnknownParam, Path: "params.zz"}}},
		{"missing required", node.KindReaction, "github.comment_issue", without(validComment(), "text"),
			[]node.Problem{{Code: node.CodeMissingParam, Path: "params.text"}}},
		{"required but empty", node.KindReaction, "github.comment_issue", with(validComment(), "text", ""),
			[]node.Problem{{Code: node.CodeMissingParam, Path: "params.text"}}},
		{"required but null", node.KindReaction, "github.comment_issue", with(validComment(), "number", nil),
			[]node.Problem{{Code: node.CodeMissingParam, Path: "params.number"}}},
		{"empty optionals count as absent", node.KindReaction, "github.comment_issue", with(with(with(validComment(),
			"locked", nil), "due", ""), "labels", []any{}), nil},
		{"string for a number", node.KindReaction, "github.comment_issue", with(validComment(), "number", "12"),
			[]node.Problem{mismatch("number", "number")}},
		{"number for a string", node.KindReaction, "github.comment_issue", with(validComment(), "text", float64(3)),
			[]node.Problem{mismatch("text", "string")}},
		{"malformed datetime", node.KindReaction, "github.comment_issue", with(validComment(), "due", "14/12/2026"),
			[]node.Problem{mismatch("due", "datetime")}},
		{"zero datetime", node.KindReaction, "github.comment_issue", with(validComment(), "due", "0001-01-01T00:00:00Z"),
			[]node.Problem{mismatch("due", "datetime")}},
		{"number for a datetime", node.KindReaction, "github.comment_issue", with(validComment(), "due", float64(1)),
			[]node.Problem{mismatch("due", "datetime")}},
		{"text for a list", node.KindReaction, "github.comment_issue", with(validComment(), "labels", "bug"),
			[]node.Problem{mismatch("labels", "string_list")}},
		{"list with a number", node.KindReaction, "github.comment_issue", with(validComment(), "labels", []any{"bug", 1.0}),
			[]node.Problem{mismatch("labels", "string_list")}},
		{"string for a boolean", node.KindReaction, "github.comment_issue", with(validComment(), "locked", "true"),
			[]node.Problem{mismatch("locked", "boolean")}},
		{"lone key path for a number is deferred", node.KindReaction, "github.comment_issue",
			with(validComment(), "number", "{{ trigger.number }}"), nil},
		{"key path inside text for a number", node.KindReaction, "github.comment_issue",
			with(validComment(), "number", "#{{ trigger.number }}"), []node.Problem{mismatch("number", "number")}},
		{"key path inside text for a string is deferred", node.KindReaction, "github.comment_issue",
			with(validComment(), "text", "New: {{ trigger.title }}"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := reg.ValidateParams(tt.kind, tt.typeID, tt.params)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ValidateParams() =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestValidateParamsCallsNodeWithKnownTypedValues(t *testing.T) {
	var seen node.Values
	reaction := fakeReaction{spec: commentIssueSpec(), validate: func(p node.Values) []node.ParamError {
		seen = p
		return []node.ParamError{{Param: "repo", Reason: "must be owner/repository"}}
	}}
	reg := mustRegistry(t, githubService(fakeAction{spec: issueOpenedSpec()}, reaction))
	params := map[string]any{
		"repo":   "area",
		"number": "{{ trigger.number }}",
		"text":   "New: {{ trigger.title }}",
		"locked": false,
		"due":    "2026-12-14T09:00:00+01:00",
		"labels": []any{"bug"},
		"ignore": "unknown params are not passed",
	}

	got := reg.ValidateParams(node.KindReaction, "github.comment_issue", params)

	want := []node.Problem{
		{Code: node.CodeUnknownParam, Path: "params.ignore"},
		{Code: node.CodeInvalidParamValue, Path: "params.repo", Args: map[string]string{"reason": "must be owner/repository"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ValidateParams() =\n%+v\nwant\n%+v", got, want)
	}
	due := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	wantSeen := node.Values{"repo": "area", "locked": false, "labels": []string{"bug"}}
	if d, ok := seen["due"].(time.Time); !ok || !d.Equal(due) {
		t.Errorf("node saw due = %#v, want %v", seen["due"], due)
	}
	delete(seen, "due")
	if !reflect.DeepEqual(seen, wantSeen) {
		t.Errorf("node saw %#v, want %#v (no key path, no unknown param)", seen, wantSeen)
	}
}

func TestValidateParamsSkipsNodeOnUnknownType(t *testing.T) {
	called := false
	reaction := fakeReaction{spec: commentIssueSpec(), validate: func(node.Values) []node.ParamError {
		called = true
		return nil
	}}
	reg := mustRegistry(t, githubService(fakeAction{spec: issueOpenedSpec()}, reaction))

	reg.ValidateParams(node.KindAction, "github.comment_issue", validComment())

	if called {
		t.Error("the reaction's Validate was called for an Action lookup")
	}
}

// References reads a value as ValidateParams and Substitute do: every key
// path of a text, a lone key path in a parameter of another type, nothing in
// a literal.
func TestReferences(t *testing.T) {
	title := keypath.Ref{Node: "trigger", Key: "title"}
	number := keypath.Ref{Node: "node_2", Key: "number"}
	tests := []struct {
		name  string
		typ   node.Type
		value any
		want  []keypath.Ref
	}{
		{"every key path of a text, repeated ones included", node.TypeString,
			"{{ trigger.title }} #{{node_2.number}} {{ trigger.title }}", []keypath.Ref{title, number, title}},
		{"a text without key path", node.TypeString, "Hello {{ trigger }}", nil},
		{"a lone key path", node.TypeNumber, "{{ node_2.number }}", []keypath.Ref{number}},
		{"text around a key path outside a text", node.TypeNumber, "#{{ node_2.number }}", nil},
		{"a literal", node.TypeNumber, float64(12), nil},
		{"braces inside the items of a list", node.TypeStringList, []any{"{{ trigger.title }}"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := node.References(tt.typ, tt.value); !slices.Equal(got, tt.want) {
				t.Errorf("References(%s, %v) = %v, want %v", tt.typ, tt.value, got, tt.want)
			}
		})
	}
}
