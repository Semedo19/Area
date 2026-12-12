package node_test

import (
	"context"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"area/server/internal/node"
)

// runScope is a run of the MVP workflow: an issue opened without a body,
// then a comment. Both nodes leave an optional key missing: trigger.body and
// node_1.comment_id.
func runScope() node.Scope {
	return node.Scope{
		"trigger": {Type: "github.issue_opened", Values: node.Values{
			"title":  "Build broken",
			"labels": []string{"bug", "docs"},
			"number": float64(42),
		}},
		"node_1": {Type: "github.comment_issue", Values: node.Values{
			"comment_url": "https://github.com/team/area/issues/42#c1",
			"created_at":  time.Date(2026, 12, 5, 15, 0, 0, 500_000_000, time.FixedZone("CET", 3600)),
			"pinned":      false,
			"mentions":    []string{},
		}},
	}
}

// scopeWith returns runScope with one value set, nil included.
func scopeWith(nodeID, key string, value any) node.Scope {
	return editScope(nodeID, func(v node.Values) { v[key] = value })
}

// scopeWithout returns runScope without one key.
func scopeWithout(nodeID, key string) node.Scope {
	return editScope(nodeID, func(v node.Values) { delete(v, key) })
}

func editScope(nodeID string, edit func(node.Values)) node.Scope {
	scope := runScope()
	values := maps.Clone(scope[nodeID].Values)
	edit(values)
	scope[nodeID] = node.Published{Type: scope[nodeID].Type, Values: values}
	return scope
}

func substitute(t *testing.T, params map[string]any, scope node.Scope) (map[string]any, []string, error) {
	t.Helper()
	return mustRegistry(t, defaultGithub()).Substitute("github.comment_issue", params, scope)
}

func TestSubstituteWritesEachTypeAsText(t *testing.T) {
	tests := []struct {
		name   string
		scope  node.Scope
		lookup string
		want   string
	}{
		{"string", runScope(), "{{ trigger.title }}", "[Build broken]"},
		{"whole number", runScope(), "{{ trigger.number }}", "[42]"},
		{"decimal number", scopeWith("trigger", "number", 3.5), "{{ trigger.number }}", "[3.5]"},
		{"negative number", scopeWith("trigger", "number", -0.25), "{{ trigger.number }}", "[-0.25]"},
		{"integer published as int", scopeWith("trigger", "number", 7), "{{ trigger.number }}", "[7]"},
		{"large number without exponent", scopeWith("trigger", "number", 1e21), "{{ trigger.number }}",
			"[1000000000000000000000]"},
		{"boolean", runScope(), "{{ node_1.pinned }}", "[false]"},
		{"datetime in UTC to the second", runScope(), "{{ node_1.created_at }}", "[2026-12-05T14:00:00Z]"},
		{"list", runScope(), "{{ trigger.labels }}", "[bug, docs]"},
		{"empty list", runScope(), "{{ node_1.mentions }}", "[]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, missing, err := substitute(t, with(validComment(), "text", "["+tt.lookup+"]"), tt.scope)

			if err != nil {
				t.Fatalf("Substitute: %v", err)
			}
			if out["text"] != tt.want || len(missing) != 0 {
				t.Errorf("text = %q, missing %v; want %q, nothing missing", out["text"], missing, tt.want)
			}
		})
	}
}

func TestSubstituteMissingValueInTextBecomesEmpty(t *testing.T) {
	tests := []struct {
		name        string
		scope       node.Scope
		text        string
		want        string
		wantMissing []string
	}{
		{"optional key absent", runScope(), "Body: {{ trigger.body }}.", "Body: .", []string{"trigger.body"}},
		{"optional key null", scopeWith("trigger", "body", nil), "Body: {{ trigger.body }}.", "Body: .",
			[]string{"trigger.body"}},
		{"listed once, sorted", runScope(), "{{ trigger.body }}{{ node_1.comment_id }} {{ trigger.body }}", " ",
			[]string{"node_1.comment_id", "trigger.body"}},
		{"empty text is present", scopeWith("trigger", "body", ""), "Body: {{ trigger.body }}.", "Body: .", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, missing, err := substitute(t, with(validComment(), "text", tt.text), tt.scope)

			if err != nil {
				t.Fatalf("Substitute: %v", err)
			}
			if out["text"] != tt.want || !slices.Equal(missing, tt.wantMissing) {
				t.Errorf("text = %q, missing %v; want %q, missing %v", out["text"], missing, tt.want, tt.wantMissing)
			}
		})
	}
}

// TestSubstituteNeverEvaluates covers template injection: what a value or
// the user's text holds is copied, never read as a key path nor run.
func TestSubstituteNeverEvaluates(t *testing.T) {
	tests := []struct {
		name  string
		scope node.Scope
		text  string
		want  string
	}{
		{"value holding a key path", scopeWith("trigger", "title", "{{ node_1.comment_url }}"),
			"Title: {{ trigger.title }}", "Title: {{ node_1.comment_url }}"},
		{"values pointing at each other",
			scopeWith("trigger", "title", "{{ node_1.pinned }}"),
			"{{ trigger.title }} {{ node_1.pinned }}", "{{ node_1.pinned }} false"},
		{"value holding a Go template", scopeWith("trigger", "title", `{{ printf "%s" .Env }}`),
			"{{ trigger.title }}", `{{ printf "%s" .Env }}`},
		{"expressions in the user's text", runScope(),
			`{{ trigger.number + 1 }} {{ trigger.title | upper }} {{ .Env.SECRET }} {{ trigger.author.login }}`,
			`{{ trigger.number + 1 }} {{ trigger.title | upper }} {{ .Env.SECRET }} {{ trigger.author.login }}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, missing, err := substitute(t, with(validComment(), "text", tt.text), tt.scope)

			if err != nil {
				t.Fatalf("Substitute: %v", err)
			}
			if out["text"] != tt.want || len(missing) != 0 {
				t.Errorf("text = %q, missing %v; want %q, nothing missing", out["text"], missing, tt.want)
			}
		})
	}
}

// TestSubstituteTypedParamsReachExecute checks that a lone key path takes
// the JSON form Execute reads, and that the node receives the typed values.
func TestSubstituteTypedParamsReachExecute(t *testing.T) {
	var got node.ExecInput
	reaction := fakeReaction{spec: commentIssueSpec(), execute: func(_ context.Context, in node.ExecInput) (node.Values, error) {
		got = in
		return node.Values{"comment_url": "https://github.com/team/area/issues/42#c2"}, nil
	}}
	reg := mustRegistry(t, githubService(fakeAction{spec: issueOpenedSpec()}, reaction))
	params := map[string]any{
		"repo":   "team/area",
		"number": "{{ trigger.number }}",
		"text":   "Thanks!",
		"locked": "{{ node_1.pinned }}",
		"due":    "{{ node_1.created_at }}",
		"labels": "{{ trigger.labels }}",
	}

	out, missing, err := reg.Substitute("github.comment_issue", params, runScope())
	if err != nil {
		t.Fatalf("Substitute: %v", err)
	}
	if _, err := reg.Execute(context.Background(), "github.comment_issue", out, node.Call{HTTP: http.DefaultClient}); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	want := map[string]any{
		"repo": "team/area", "number": float64(42), "text": "Thanks!", "locked": false,
		"due": "2026-12-05T15:00:00.5+01:00", "labels": []any{"bug", "docs"},
	}
	if !reflect.DeepEqual(out, want) || len(missing) != 0 {
		t.Errorf("Substitute = %#v, missing %v; want %#v, nothing missing", out, missing, want)
	}
	due, _ := got.Params["due"].(time.Time)
	if !due.Equal(time.Date(2026, 12, 5, 14, 0, 0, 500_000_000, time.UTC)) {
		t.Errorf("node received due = %v, want the published instant", got.Params["due"])
	}
	labels, _ := got.Params["labels"].([]string)
	if !slices.Equal(labels, []string{"bug", "docs"}) || got.Params["number"] != float64(42) {
		t.Errorf("node received %#v, want the published labels and number", got.Params)
	}
}

func TestSubstituteMissingTypedValueFails(t *testing.T) {
	tests := []struct {
		name   string
		scope  node.Scope
		params map[string]any
		detail string
	}{
		{"required parameter", runScope(), with(validComment(), "number", "{{ node_1.comment_id }}"),
			"params.number: node_1.comment_id"},
		{"optional parameter", scopeWithout("node_1", "created_at"),
			with(validComment(), "due", "{{ node_1.created_at }}"), "params.due: node_1.created_at"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, _, err := substitute(t, tt.params, tt.scope)

			wantNodeError(t, err, node.CodeMissingValue, false, tt.detail)
			if out != nil {
				t.Errorf("params = %v, want none on failure", out)
			}
		})
	}
}

func TestSubstituteRefusesKeyPathsOutsideTheDeclaration(t *testing.T) {
	unknownType := runScope()
	unknownType["node_1"] = node.Published{Type: "github.removed", Values: runScope()["node_1"].Values}
	tests := []struct {
		name   string
		scope  node.Scope
		params map[string]any
		detail string
	}{
		{"key not declared", runScope(), with(validComment(), "text", "{{ trigger.titel }}"),
			"params.text: trigger.titel: not published by github.issue_opened"},
		{"node not in the run", runScope(), with(validComment(), "text", "{{ node_9.comment_url }}"),
			"params.text: node_9.comment_url: no such node in this run"},
		{"unknown node type", unknownType, with(validComment(), "text", "{{ node_1.pinned }}"),
			`unknown node type "github.removed"`},
		{"type other than the parameter's", runScope(), with(validComment(), "number", "{{ trigger.title }}"),
			"params.number: trigger.title is a string, want number"},
		{"required key absent", scopeWithout("trigger", "title"), with(validComment(), "text", "{{ trigger.title }}"),
			"params.text: trigger.title: required key missing"},
		{"value of the wrong type", scopeWith("trigger", "labels", "s3cr3t"),
			with(validComment(), "text", "{{ trigger.labels }}"), "trigger.labels: want string_list, got string"},
		{"checked before missing values", runScope(),
			with(with(validComment(), "number", "{{ node_1.comment_id }}"), "text", "{{ trigger.titel }}"),
			"trigger.titel"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, _, err := substitute(t, tt.params, tt.scope)

			wantNodeError(t, err, node.CodeInvalidParams, false, tt.detail)
			if out != nil {
				t.Errorf("params = %v, want none on failure", out)
			}
			if strings.Contains(err.Error(), "s3cr3t") || strings.Contains(err.Error(), "Build broken") {
				t.Errorf("error %q quotes a published value", err)
			}
		})
	}
}

// outdated marks the values of a node of scope as possibly following an
// older declaration, as on a replay (ADR 0013).
func outdated(scope node.Scope, nodeID string) node.Scope {
	published := scope[nodeID]
	published.Outdated = true
	scope[nodeID] = published
	return scope
}

// TestSubstituteOutdatedNodeKeysCountAsMissing covers a replay whose
// recorded values follow an older declaration, after a change to the node or
// to its node type: what the current declaration lacks there is missing
// (ADR 0013).
func TestSubstituteOutdatedNodeKeysCountAsMissing(t *testing.T) {
	tests := []struct {
		name        string
		scope       node.Scope
		text        string
		want        string
		wantMissing []string
	}{
		{"required key absent", outdated(scopeWithout("trigger", "title"), "trigger"),
			"Title: {{ trigger.title }}.", "Title: .", []string{"trigger.title"}},
		{"value of an older type", outdated(scopeWith("trigger", "labels", "bug"), "trigger"),
			"Labels: {{ trigger.labels }}.", "Labels: .", []string{"trigger.labels"}},
		{"conforming value kept", outdated(runScope(), "trigger"),
			"Title: {{ trigger.title }}.", "Title: Build broken.", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, missing, err := substitute(t, with(validComment(), "text", tt.text), tt.scope)

			if err != nil {
				t.Fatalf("Substitute: %v", err)
			}
			if out["text"] != tt.want || !slices.Equal(missing, tt.wantMissing) {
				t.Errorf("text = %q, missing %v; want %q, missing %v", out["text"], missing, tt.want, tt.wantMissing)
			}
		})
	}
}

func TestSubstituteOutdatedNodeStillChecksTheDeclaration(t *testing.T) {
	scope := outdated(scopeWithout("trigger", "number"), "trigger")

	_, _, err := substitute(t, with(validComment(), "number", "{{ trigger.number }}"), scope)
	wantNodeError(t, err, node.CodeMissingValue, false, "params.number: trigger.number")

	_, _, err = substitute(t, with(validComment(), "text", "{{ trigger.titel }}"), scope)
	wantNodeError(t, err, node.CodeInvalidParams, false, "trigger.titel: not published by github.issue_opened")
}

func TestSubstituteUnknownReaction(t *testing.T) {
	for _, typeID := range []string{"github.nope", "github.issue_opened"} {
		_, _, err := mustRegistry(t, defaultGithub()).Substitute(typeID, validComment(), runScope())

		wantNodeError(t, err, node.CodeUnknownNodeType, false, typeID)
	}
}

// TestSubstituteCopiesTheRest checks that only key paths change: literal
// values, braces inside a list and undeclared parameters are copied, for
// Execute to check, and the caller's params are left untouched.
func TestSubstituteCopiesTheRest(t *testing.T) {
	params := map[string]any{
		"repo":   "team/area",
		"number": float64(12),
		"text":   float64(5),
		"locked": nil,
		"labels": []any{"{{ trigger.title }}"},
		"due":    " {{ node_1.created_at }}",
		"extra":  "{{ trigger.title }}",
	}
	before := maps.Clone(params)

	out, missing, err := substitute(t, params, runScope())

	if err != nil {
		t.Fatalf("Substitute: %v", err)
	}
	if !reflect.DeepEqual(out, before) || len(missing) != 0 {
		t.Errorf("Substitute = %#v, missing %v; want the params copied as is", out, missing)
	}
	out["repo"] = "other/repo"
	if !reflect.DeepEqual(params, before) {
		t.Errorf("params changed to %#v, want them untouched", params)
	}
}
