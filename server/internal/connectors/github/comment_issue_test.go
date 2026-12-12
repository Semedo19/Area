package github_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"area/server/internal/node"
)

const commentIssue = "github.comment_issue"

// fakeComments is a fake POST /repos/{owner}/{repo}/issues/{number}/comments
// that records what it received.
type fakeComments struct {
	path, accept, version, contentType string
	body                               map[string]any
	calls                              atomic.Int32
}

func (f *fakeComments) server(t *testing.T, status int, answer string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		f.path = r.URL.Path
		f.accept, f.version = r.Header.Get("Accept"), r.Header.Get("X-GitHub-Api-Version")
		f.contentType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&f.body); err != nil {
			t.Errorf("request body: %v", err)
		}
		w.WriteHeader(status)
		respond(w, answer)
	}))
	t.Cleanup(server.Close)
	return server
}

const created = `{"id": 99, "html_url": "https://github.com/team/area/issues/42#issuecomment-99"}`

func execute(t *testing.T, apiURL string, params map[string]any) (node.Values, error) {
	t.Helper()
	return registry(t, apiURL).Execute(context.Background(), commentIssue, params, node.Call{HTTP: http.DefaultClient})
}

func comment(repoName string, number float64, text string) map[string]any {
	return map[string]any{"repo": repoName, "number": number, "text": text}
}

func TestExecutePostsTheComment(t *testing.T) {
	var fake fakeComments
	server := fake.server(t, http.StatusCreated, created)

	got, err := execute(t, server.URL, comment("team/area", 42, "Thanks, we look into it."))

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if fake.path != "/repos/team/area/issues/42/comments" {
		t.Errorf("path = %s", fake.path)
	}
	if fake.accept != "application/vnd.github+json" || fake.version != "2022-11-28" || fake.contentType != "application/json" {
		t.Errorf("headers: Accept %q, version %q, Content-Type %q", fake.accept, fake.version, fake.contentType)
	}
	if want := map[string]any{"body": "Thanks, we look into it."}; !reflect.DeepEqual(fake.body, want) {
		t.Errorf("request body = %v, want %v", fake.body, want)
	}
	want := node.Values{"comment_url": "https://github.com/team/area/issues/42#issuecomment-99"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Execute() = %v, want %v", got, want)
	}
}

// The workflow of the MVP: the comment names the issue that started the run,
// through key paths substituted just before Execute (ADR 0009).
func TestExecuteCommentsTheIssueOfTheTrigger(t *testing.T) {
	var fake fakeComments
	server := fake.server(t, http.StatusCreated, created)
	reg := registry(t, server.URL)
	scope := node.Scope{"trigger": {Type: issueOpened, Values: node.Values{
		"title": "Build broken", "author": "octocat", "labels": []string{"bug"},
		"url": "https://github.com/team/area/issues/42", "number": float64(42), "repo": "team/area",
	}}}
	params := map[string]any{
		"repo":   "{{ trigger.repo }}",
		"number": "{{ trigger.number }}",
		"text":   "Thanks @{{ trigger.author }}, {{ trigger.title }} is triaged.",
	}

	substituted, missing, err := reg.Substitute(commentIssue, params, scope)
	if err != nil || len(missing) != 0 {
		t.Fatalf("Substitute() = %v, %v, %v", substituted, missing, err)
	}
	_, err = reg.Execute(context.Background(), commentIssue, substituted, node.Call{HTTP: http.DefaultClient})

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if fake.path != "/repos/team/area/issues/42/comments" || fake.body["body"] != "Thanks @octocat, Build broken is triaged." {
		t.Fatalf("posted %v to %s", fake.body, fake.path)
	}
}

func TestExecuteClassifiesTheFailures(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		header    [2]string
		code      string
		retryable bool
		message   string
	}{
		{"issue or repository not found", http.StatusNotFound, [2]string{}, node.CodeNotFound, false, "public"},
		{"locked issue", http.StatusForbidden, [2]string{}, node.CodeForbidden, false, ""},
		{"rate limit as a 403", http.StatusForbidden, [2]string{"X-RateLimit-Remaining", "0"}, node.CodeRateLimited, true, ""},
		{"issues disabled", http.StatusGone, [2]string{}, node.CodeBadRequest, false, ""},
		{"comment refused", http.StatusUnprocessableEntity, [2]string{}, node.CodeBadRequest, false, ""},
		{"token revoked", http.StatusUnauthorized, [2]string{}, node.CodeTokenRejected, false, ""},
		{"service down", http.StatusServiceUnavailable, [2]string{}, node.CodeServiceUnavailable, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tt.header[0] != "" {
					w.Header().Set(tt.header[0], tt.header[1])
				}
				w.WriteHeader(tt.status)
				respond(w, `{"message": "x"}`)
			}))
			defer server.Close()

			_, err := execute(t, server.URL, comment("team/area", 42, "hello"))

			wantNodeError(t, err, tt.code, tt.retryable)
			var nodeErr *node.Error
			if tt.message != "" && (!errors.As(err, &nodeErr) || !strings.Contains(nodeErr.Message, tt.message)) {
				t.Errorf("message of %v does not mention %q", err, tt.message)
			}
		})
	}
}

// A created comment without its link breaks the declaration: the registry
// fails the node with invalid_response.
func TestExecuteNeedsTheLinkOfTheComment(t *testing.T) {
	var fake fakeComments
	server := fake.server(t, http.StatusCreated, `{"id": 99}`)

	_, err := execute(t, server.URL, comment("team/area", 42, "hello"))

	wantNodeError(t, err, node.CodeInvalidResponse, false)
}

// The rules of the parameters are checked before any call: at save time on
// literal values, and at run time on the substituted ones, where a text made
// only of missing key paths is empty (ADR 0009).
func TestExecuteRefusesInvalidParamsWithoutCallingGitHub(t *testing.T) {
	tests := []struct {
		name   string
		params map[string]any
	}{
		{"empty text", comment("team/area", 42, "")},
		{"blank text", comment("team/area", 42, " \n ")},
		{"text too long", comment("team/area", 42, strings.Repeat("é", 65537))},
		{"number zero", comment("team/area", 0, "hello")},
		{"negative number", comment("team/area", -3, "hello")},
		{"number with a fraction", comment("team/area", 4.5, "hello")},
		{"number past 2^53", comment("team/area", 1<<53+2, "hello")},
		{"malformed repository", comment("team", 42, "hello")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fake fakeComments
			server := fake.server(t, http.StatusCreated, created)

			_, err := execute(t, server.URL, tt.params)

			wantNodeError(t, err, node.CodeInvalidParams, false)
			if fake.calls.Load() != 0 {
				t.Fatal("GitHub was called")
			}
		})
	}
}

func TestValidateCommentAtSave(t *testing.T) {
	reg := registry(t, "http://unused")
	valid := []map[string]any{
		comment("team/area", 42, "hello"),
		comment("team/area", 42, strings.Repeat("é", 65536)),
		comment("team/area", 1<<53, "hello"),
		{"repo": "{{ trigger.repo }}", "number": "{{ trigger.number }}", "text": "{{ trigger.title }}"},
	}
	for _, params := range valid {
		if got := reg.ValidateParams(node.KindReaction, commentIssue, params); len(got) != 0 {
			t.Errorf("ValidateParams(%v) = %+v, want no problem", params["number"], got)
		}
	}
	got := reg.ValidateParams(node.KindReaction, commentIssue, comment("team/area", 1.5, "hello"))
	if len(got) != 1 || got[0].Code != node.CodeInvalidParamValue || got[0].Path != "params.number" {
		t.Fatalf("ValidateParams() = %+v, want invalid_param_value on params.number", got)
	}
}
