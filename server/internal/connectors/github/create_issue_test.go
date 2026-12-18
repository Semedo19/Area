package github_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"area/server/internal/node"
)

const createIssue = "github.create_issue"

// fakeIssues is a fake POST /repos/{owner}/{repo}/issues that records what it
// received.
type fakeIssues struct {
	path  string
	body  map[string]any
	calls atomic.Int32
}

func (f *fakeIssues) server(t *testing.T, status int, answer string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		f.path = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&f.body); err != nil {
			t.Errorf("request body: %v", err)
		}
		w.WriteHeader(status)
		respond(w, answer)
	}))
	t.Cleanup(server.Close)
	return server
}

const openedIssue = `{"id": 7, "number": 12, "html_url": "https://github.com/team/area/issues/12",
	"labels": [{"name": "ci"}]}`

func open(t *testing.T, apiURL string, params map[string]any) (node.Values, error) {
	t.Helper()
	return registry(t, apiURL).Execute(context.Background(), createIssue, params, node.Call{HTTP: http.DefaultClient})
}

func TestExecuteOpensTheIssue(t *testing.T) {
	var fake fakeIssues
	server := fake.server(t, http.StatusCreated, openedIssue)

	got, err := open(t, server.URL, map[string]any{
		"repo": "team/area", "title": "CI broken", "body": "See the run", "labels": []any{"ci"},
	})

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if fake.path != "/repos/team/area/issues" {
		t.Errorf("path = %s", fake.path)
	}
	wantBody := map[string]any{"title": "CI broken", "body": "See the run", "labels": []any{"ci"}}
	if !reflect.DeepEqual(fake.body, wantBody) {
		t.Errorf("request body = %v, want %v", fake.body, wantBody)
	}
	want := node.Values{"number": float64(12), "url": "https://github.com/team/area/issues/12", "labels": []string{"ci"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Execute() = %v, want %v", got, want)
	}
}

// Without push access, GitHub opens the issue and drops the labels: the node
// succeeds and publishes the labels set, none here.
func TestExecuteSucceedsWhenGitHubDropsTheLabels(t *testing.T) {
	var fake fakeIssues
	server := fake.server(t, http.StatusCreated, `{"number": 12, "html_url": "https://github.com/x/y/issues/12", "labels": []}`)

	got, err := open(t, server.URL, map[string]any{"repo": "x/y", "title": "CI broken", "labels": []any{"ci", "bug"}})

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if labels, _ := got["labels"].([]string); labels == nil || len(labels) != 0 {
		t.Fatalf("labels = %#v, want an empty list", got["labels"])
	}
}

// The optional parameters left empty are not sent.
func TestExecuteSendsTheTitleAlone(t *testing.T) {
	var fake fakeIssues
	server := fake.server(t, http.StatusCreated, openedIssue)

	if _, err := open(t, server.URL, map[string]any{"repo": "team/area", "title": "CI broken", "body": "", "labels": []any{}}); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if want := map[string]any{"title": "CI broken"}; !reflect.DeepEqual(fake.body, want) {
		t.Fatalf("request body = %v, want %v", fake.body, want)
	}
}

// GitHub refuses a title past 256 characters: a longer one is cut to 255
// and an ellipsis, counted in characters, not bytes.
func TestExecuteCutsALongTitle(t *testing.T) {
	tests := []struct {
		name, title, want string
	}{
		{"at the limit", strings.Repeat("é", 256), strings.Repeat("é", 256)},
		{"past the limit", strings.Repeat("é", 300), strings.Repeat("é", 255) + "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fake fakeIssues
			server := fake.server(t, http.StatusCreated, openedIssue)

			if _, err := open(t, server.URL, map[string]any{"repo": "team/area", "title": tt.title}); err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if fake.body["title"] != tt.want {
				t.Fatalf("title sent = %d characters, want %d", len([]rune(fake.body["title"].(string))), len([]rune(tt.want)))
			}
		})
	}
}

// The workflow « CI cassée »: the issue names the failed run, through key
// paths substituted just before Execute (ADR 0009).
func TestExecuteOpensAnIssueForTheFailedRun(t *testing.T) {
	var fake fakeIssues
	server := fake.server(t, http.StatusCreated, openedIssue)
	reg := registry(t, server.URL)
	scope := node.Scope{"trigger": {Type: runFailed, Values: node.Values{
		"workflow": "Server", "title": "fix(server): x", "branch": "main", "commit": "abc123",
		"author": "octocat", "conclusion": "failure", "url": "https://github.com/team/area/actions/runs/9",
		"repo": "team/area",
	}}}
	params := map[string]any{
		"repo":  "{{ trigger.repo }}",
		"title": "{{ trigger.workflow }} broken on {{ trigger.branch }}",
		"body":  "@{{ trigger.author }}: {{ trigger.url }}",
	}

	substituted, missing, err := reg.Substitute(createIssue, params, scope)
	if err != nil || len(missing) != 0 {
		t.Fatalf("Substitute() = %v, %v, %v", substituted, missing, err)
	}
	if _, err := reg.Execute(context.Background(), createIssue, substituted, node.Call{HTTP: http.DefaultClient}); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	want := map[string]any{"title": "Server broken on main", "body": "@octocat: https://github.com/team/area/actions/runs/9"}
	if fake.path != "/repos/team/area/issues" || !reflect.DeepEqual(fake.body, want) {
		t.Fatalf("posted %v to %s", fake.body, fake.path)
	}
}

func TestExecuteIssueClassifiesTheFailures(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		code      string
		retryable bool
	}{
		{"repository not found", http.StatusNotFound, node.CodeNotFound, false},
		{"issues disabled", http.StatusGone, node.CodeBadRequest, false},
		{"issue refused", http.StatusUnprocessableEntity, node.CodeBadRequest, false},
		{"forbidden", http.StatusForbidden, node.CodeForbidden, false},
		{"service down", http.StatusServiceUnavailable, node.CodeServiceUnavailable, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fake fakeIssues
			server := fake.server(t, tt.status, `{"message": "x"}`)

			_, err := open(t, server.URL, map[string]any{"repo": "team/area", "title": "x"})

			wantNodeError(t, err, tt.code, tt.retryable)
		})
	}
}

// An opened issue without its number or link breaks the declaration.
func TestExecuteNeedsTheNumberAndLinkOfTheIssue(t *testing.T) {
	for _, answer := range []string{`{"html_url": "https://github.com/x/y/issues/1"}`, `{"number": 1}`} {
		var fake fakeIssues
		server := fake.server(t, http.StatusCreated, answer)

		_, err := open(t, server.URL, map[string]any{"repo": "team/area", "title": "x"})

		wantNodeError(t, err, node.CodeInvalidResponse, false)
	}
}

func TestExecuteIssueRefusesInvalidParamsWithoutCallingGitHub(t *testing.T) {
	tests := []struct {
		name   string
		params map[string]any
	}{
		{"blank title", map[string]any{"repo": "team/area", "title": " \n"}},
		{"body too long", map[string]any{"repo": "team/area", "title": "x", "body": strings.Repeat("é", 65537)}},
		{"blank label", map[string]any{"repo": "team/area", "title": "x", "labels": []any{"ci", " "}}},
		{"malformed repository", map[string]any{"repo": "team", "title": "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fake fakeIssues
			server := fake.server(t, http.StatusCreated, openedIssue)

			_, err := open(t, server.URL, tt.params)

			wantNodeError(t, err, node.CodeInvalidParams, false)
			if fake.calls.Load() != 0 {
				t.Fatal("GitHub was called")
			}
		})
	}
}
