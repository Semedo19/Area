package node_test

import (
	"context"
	"errors"
	"math"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"area/server/internal/node"
)

func reactionReturning(out node.Values, err error) fakeReaction {
	return fakeReaction{spec: commentIssueSpec(), execute: func(context.Context, node.ExecInput) (node.Values, error) {
		return out, err
	}}
}

func execute(t *testing.T, reaction fakeReaction, params map[string]any) (node.Values, error) {
	t.Helper()
	reg := mustRegistry(t, githubService(fakeAction{spec: issueOpenedSpec()}, reaction))
	return reg.Execute(context.Background(), "github.comment_issue", params, http.DefaultClient)
}

// wantNodeError checks that err is a *node.Error with this code and retry
// flag, and that its message mentions detail.
func wantNodeError(t *testing.T, err error, code string, retryable bool, detail string) {
	t.Helper()
	var nodeErr *node.Error
	if !errors.As(err, &nodeErr) {
		t.Fatalf("error = %v (%T), want a *node.Error", err, err)
	}
	if nodeErr.Code != code || nodeErr.Retryable != retryable {
		t.Errorf("error = %+v, want code %q, retryable %v", nodeErr, code, retryable)
	}
	if !strings.Contains(nodeErr.Message, detail) {
		t.Errorf("error message = %q, want it to mention %q", nodeErr.Message, detail)
	}
}

func TestExecutePassesTypedParamsAndClient(t *testing.T) {
	client := &http.Client{}
	var got node.ExecInput
	reaction := fakeReaction{spec: commentIssueSpec(), execute: func(_ context.Context, in node.ExecInput) (node.Values, error) {
		got = in
		return node.Values{"comment_url": "https://github.com/team/area/issues/12#c1"}, nil
	}}
	reg := mustRegistry(t, githubService(fakeAction{spec: issueOpenedSpec()}, reaction))
	params := with(with(validComment(), "due", "2026-12-14T09:00:00Z"), "labels", []any{"bug"})

	out, err := reg.Execute(context.Background(), "github.comment_issue", params, client)

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if out["comment_url"] != "https://github.com/team/area/issues/12#c1" {
		t.Errorf("outputs = %+v", out)
	}
	if got.HTTP != client {
		t.Error("the node did not receive the client given to Execute")
	}
	want := node.Values{"repo": "team/area", "number": float64(12), "text": "Thanks!",
		"due": time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), "labels": []string{"bug"}}
	if !reflect.DeepEqual(got.Params, want) {
		t.Errorf("node params = %#v, want %#v", got.Params, want)
	}
}

func TestExecuteAcceptsResolvedValues(t *testing.T) {
	// After substitution, a text whose key path was missing is empty (ADR
	// 0009), and a value may hold braces copied from a third-party service.
	params := with(with(validComment(), "text", ""), "repo", "{{ not.a_reference }}")

	if _, err := execute(t, reactionReturning(node.Values{"comment_url": "u"}, nil), params); err != nil {
		t.Errorf("Execute: %v", err)
	}
}

func TestExecuteRejectsBeforeCallingTheNode(t *testing.T) {
	tests := []struct {
		name     string
		typeID   string
		params   map[string]any
		validate func(node.Values) []node.ParamError
		code     string
		detail   string
	}{
		{"unknown type", "github.close_issue", validComment(), nil, node.CodeUnknownNodeType, "github.close_issue"},
		{"action type", "github.issue_opened", validComment(), nil, node.CodeUnknownNodeType, "github.issue_opened"},
		{"missing required", "github.comment_issue", without(validComment(), "number"), nil, node.CodeInvalidParams,
			"params.number: missing_param"},
		{"wrong type", "github.comment_issue", with(validComment(), "number", "{{ trigger.number }}"), nil,
			node.CodeInvalidParams, "params.number: param_type_mismatch"},
		{"unknown param", "github.comment_issue", with(validComment(), "extra", "x"), nil, node.CodeInvalidParams,
			"params.extra: unknown_param"},
		{"rejected by the node", "github.comment_issue", validComment(), func(node.Values) []node.ParamError {
			return []node.ParamError{{Param: "repo", Reason: "must be owner/repository"}}
		}, node.CodeInvalidParams, "params.repo: invalid_param_value (must be owner/repository)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			reaction := fakeReaction{spec: commentIssueSpec(), validate: tt.validate,
				execute: func(context.Context, node.ExecInput) (node.Values, error) {
					called = true
					return node.Values{}, nil
				}}
			reg := mustRegistry(t, githubService(fakeAction{spec: issueOpenedSpec()}, reaction))

			_, err := reg.Execute(context.Background(), tt.typeID, tt.params, http.DefaultClient)

			wantNodeError(t, err, tt.code, false, tt.detail)
			if called {
				t.Error("the node was executed despite invalid input")
			}
		})
	}
}

func TestExecuteReturnsNodeErrorsUnchanged(t *testing.T) {
	temporary := node.Temporary("service_unavailable", "GitHub answered 503")
	_, err := execute(t, reactionReturning(nil, temporary), validComment())
	if !errors.Is(err, temporary) {
		t.Errorf("Execute error = %v, want the node's error", err)
	}

	plain := errors.New("connection reset")
	_, err = execute(t, reactionReturning(nil, plain), validComment())
	if !errors.Is(err, plain) {
		t.Errorf("Execute error = %v, want the node's error", err)
	}
}

func TestExecuteChecksOutputs(t *testing.T) {
	date := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		out    node.Values
		detail string // empty when the outputs conform
	}{
		{"required only", node.Values{"comment_url": "u"}, ""},
		{"with optionals", node.Values{"comment_url": "u", "created_at": date, "pinned": true}, ""},
		{"optional set to nil", node.Values{"comment_url": "u", "pinned": nil}, ""},
		{"empty string is present", node.Values{"comment_url": ""}, ""},
		{"nil outputs", nil, "outputs.comment_url: missing"},
		{"missing required", node.Values{"pinned": true}, "outputs.comment_url: missing"},
		{"undeclared key", node.Values{"comment_url": "u", "token": "secret"}, "outputs.token: not declared"},
		{"wrong type", node.Values{"comment_url": 12}, "outputs.comment_url: want string, got int"},
		{"list for a string", node.Values{"comment_url": []string{"u"}}, "outputs.comment_url: want string, got []string"},
		{"text for a boolean", node.Values{"comment_url": "u", "pinned": "yes"}, "outputs.pinned: want boolean, got string"},
		{"boolean for a string", node.Values{"comment_url": true}, "outputs.comment_url: want string, got bool"},
		{"zero datetime", node.Values{"comment_url": "u", "created_at": time.Time{}}, "outputs.created_at: want datetime"},
		{"datetime as text", node.Values{"comment_url": "u", "created_at": "2026-12-07"},
			"outputs.created_at: want datetime, got string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := execute(t, reactionReturning(tt.out, nil), validComment())
			if tt.detail == "" {
				if err != nil {
					t.Fatalf("Execute: %v", err)
				}
				if !reflect.DeepEqual(out, tt.out) {
					t.Errorf("outputs = %#v, want %#v", out, tt.out)
				}
				return
			}
			wantNodeError(t, err, node.CodeInvalidResponse, false, tt.detail)
			if out != nil {
				t.Errorf("outputs = %#v, want nil on error", out)
			}
		})
	}
}

func TestExecuteDoesNotLeakOutputValues(t *testing.T) {
	_, err := execute(t, reactionReturning(node.Values{"comment_url": "u", "token": "ghp_secret"}, nil), validComment())
	if err == nil || strings.Contains(err.Error(), "ghp_secret") {
		t.Errorf("Execute error = %v, want an error that does not quote output values", err)
	}
}

func pollWith(t *testing.T, poll func(context.Context, node.PollInput) ([]node.Occurrence, error)) ([]node.Occurrence, error) {
	t.Helper()
	reg := mustRegistry(t, githubService(fakeAction{spec: issueOpenedSpec(), poll: poll}, fakeReaction{spec: commentIssueSpec()}))
	since := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	return reg.Poll(context.Background(), "github.issue_opened", map[string]any{"repo": "team/area"}, since, http.DefaultClient)
}

func issue(id string, at time.Time) node.Occurrence {
	return node.Occurrence{ID: id, At: at, Outputs: node.Values{
		"title": "Crash", "labels": []string{"bug"}, "number": float64(12),
	}}
}

func TestPoll(t *testing.T) {
	at := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)
	var got node.PollInput
	found, err := pollWith(t, func(_ context.Context, in node.PollInput) ([]node.Occurrence, error) {
		got = in
		return []node.Occurrence{issue("101", at)}, nil
	})

	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if len(found) != 1 || found[0].ID != "101" {
		t.Errorf("occurrences = %+v", found)
	}
	if !got.Since.Equal(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)) || got.Params["repo"] != "team/area" {
		t.Errorf("node input = %+v", got)
	}
}

func TestPollChecksOccurrences(t *testing.T) {
	at := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)
	tests := []struct {
		name   string
		found  []node.Occurrence
		detail string
	}{
		{"empty id", []node.Occurrence{issue("", at)}, "occurrences[0].id: empty"},
		{"zero date", []node.Occurrence{issue("101", at), issue("102", time.Time{})}, "occurrences[1].at: zero"},
		{"bad output", []node.Occurrence{{ID: "101", At: at, Outputs: node.Values{"title": "Crash"}}},
			"occurrences[0].outputs.labels: missing"},
		{"infinite number", []node.Occurrence{{ID: "101", At: at, Outputs: node.Values{
			"title": "Crash", "labels": []string{}, "number": math.Inf(1)}}}, "occurrences[0].outputs.number: want number"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found, err := pollWith(t, func(context.Context, node.PollInput) ([]node.Occurrence, error) {
				return tt.found, nil
			})
			wantNodeError(t, err, node.CodeInvalidResponse, false, tt.detail)
			if found != nil {
				t.Errorf("occurrences = %+v, want nil on error", found)
			}
		})
	}
}

func TestPollRejectsUnknownType(t *testing.T) {
	reg := mustRegistry(t, defaultGithub())
	_, err := reg.Poll(context.Background(), "github.comment_issue", validComment(), time.Now(), http.DefaultClient)
	wantNodeError(t, err, node.CodeUnknownNodeType, false, "github.comment_issue")
}

func TestPollReturnsNodeErrorsUnchanged(t *testing.T) {
	rateLimited := node.Temporary("rate_limited", "GitHub answered 429")
	found, err := pollWith(t, func(context.Context, node.PollInput) ([]node.Occurrence, error) {
		return nil, rateLimited
	})
	if !errors.Is(err, rateLimited) || found != nil {
		t.Errorf("Poll = %v, %v, want nil and the node's error", found, err)
	}
}

func TestPollRejectsInvalidParams(t *testing.T) {
	reg := mustRegistry(t, defaultGithub())
	_, err := reg.Poll(context.Background(), "github.issue_opened", map[string]any{}, time.Now(), http.DefaultClient)
	wantNodeError(t, err, node.CodeInvalidParams, false, "params.repo: missing_param")
}

func TestErrorConstructors(t *testing.T) {
	if e := node.Temporary("rate_limited", "429"); !e.Retryable || e.Code != "rate_limited" || e.Message != "429" {
		t.Errorf("Temporary() = %+v", e)
	}
	if e := node.Permanent("not_found", "404"); e.Retryable || e.Error() != "not_found: 404" {
		t.Errorf("Permanent() = %+v, Error() = %q", e, e.Error())
	}
}
