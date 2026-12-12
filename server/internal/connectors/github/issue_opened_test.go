package github_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"area/server/internal/connectors/github"
	"area/server/internal/node"
	"area/server/internal/outbound"
)

const issueOpened = "github.issue_opened"

var since = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

// issueJSON is one item of GET /repos/{owner}/{repo}/issues, with the fields
// the Action reads, created minutes after since.
func issueJSON(id, number, minutes int, extra string) string {
	created := since.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339)
	return fmt.Sprintf(`{"id": %d, "number": %d, "title": "Issue %d", "body": "Steps to reproduce",
		"html_url": "https://github.com/team/area/issues/%d", "created_at": %q,
		"user": {"login": "octocat"}, "labels": [{"name": "bug"}, {"name": "docs"}]%s}`,
		id, number, number, number, created, extra)
}

func page(items ...string) string { return "[" + strings.Join(items, ",") + "]" }

// respond writes a fake answer of the API.
func respond(w io.Writer, body string) { _, _ = io.WriteString(w, body) }

func registry(t *testing.T, apiURL string) *node.Registry {
	t.Helper()
	reg, err := node.NewRegistry(github.NewService(apiURL))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return reg
}

func poll(t *testing.T, apiURL string, params map[string]any) (node.PollResult, error) {
	t.Helper()
	return registry(t, apiURL).Poll(context.Background(), issueOpened, params, since, node.Call{HTTP: http.DefaultClient})
}

func repo(name string) map[string]any { return map[string]any{"repo": name} }

func TestPollPublishesTheIssuesOpenedSinceTheCursor(t *testing.T) {
	var query, accept, version, path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.Path, r.URL.RawQuery
		accept, version = r.Header.Get("Accept"), r.Header.Get("X-GitHub-Api-Version")
		respond(w, page(issueJSON(2002, 8, 5, ""), issueJSON(2001, 7, 0, "")))
	}))
	defer server.Close()

	got, err := poll(t, server.URL, repo("team/area"))

	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if path != "/repos/team/area/issues" || query != "direction=desc&per_page=30&sort=created&state=all" {
		t.Errorf("request = %s?%s", path, query)
	}
	if accept != "application/vnd.github+json" || version != "2022-11-28" {
		t.Errorf("headers: Accept %q, X-GitHub-Api-Version %q", accept, version)
	}
	want := []node.Occurrence{
		{ID: "2002", At: since.Add(5 * time.Minute), Outputs: node.Values{
			"title": "Issue 8", "body": "Steps to reproduce", "author": "octocat", "labels": []string{"bug", "docs"},
			"url": "https://github.com/team/area/issues/8", "number": float64(8), "repo": "team/area",
		}},
		{ID: "2001", At: since, Outputs: node.Values{
			"title": "Issue 7", "body": "Steps to reproduce", "author": "octocat", "labels": []string{"bug", "docs"},
			"url": "https://github.com/team/area/issues/7", "number": float64(7), "repo": "team/area",
		}},
	}
	if !reflect.DeepEqual(got.Occurrences, want) || len(got.Rejected) != 0 {
		t.Fatalf("Poll() = %+v, want %+v", got, want)
	}
}

// The issues endpoint also lists pull requests, and the issues opened before
// the cursor end the scan.
func TestPollSkipsPullRequestsAndOlderIssues(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		respond(w, page(
			issueJSON(3, 3, 2, `, "pull_request": {"url": "https://api.github.com/repos/team/area/pulls/3"}`),
			issueJSON(2, 2, 1, ""),
			issueJSON(1, 1, -1, ""),
		))
	}))
	defer server.Close()

	got, err := poll(t, server.URL, repo("team/area"))

	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if len(got.Occurrences) != 1 || got.Occurrences[0].ID != "2" {
		t.Fatalf("Poll() = %+v, want issue 2 only", got.Occurrences)
	}
}

// A body left empty is null in the API: the optional key is then missing,
// and no label gives an empty list.
func TestPollLeavesOutAnEmptyBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		respond(w, `[{"id": 1, "number": 1, "title": "T", "body": null, "html_url": "https://github.com/team/area/issues/1",
			"created_at": "2026-12-11T10:00:00Z", "user": {"login": "octocat"}, "labels": []}]`)
	}))
	defer server.Close()

	got, err := poll(t, server.URL, repo("team/area"))

	if err != nil || len(got.Occurrences) != 1 {
		t.Fatalf("Poll() = %+v, %v", got, err)
	}
	outputs := got.Occurrences[0].Outputs
	if _, present := outputs["body"]; present {
		t.Errorf("body = %q, want it missing", outputs["body"])
	}
	if labels, _ := outputs["labels"].([]string); labels == nil || len(labels) != 0 {
		t.Errorf("labels = %#v, want an empty list", outputs["labels"])
	}
}

// More issues than one page: the next page is read while its issues are not
// older than the cursor.
func TestPollFollowsTheNextPage(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			respond(w, page(issueJSON(2, 2, 1, ""), issueJSON(1, 1, -1, "")))
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s/repositories/1/issues?page=2>; rel="next", <%s/x>; rel="last"`,
			server.URL, server.URL))
		respond(w, page(issueJSON(3, 3, 2, "")))
	}))
	defer server.Close()

	got, err := poll(t, server.URL, repo("team/area"))

	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if len(got.Occurrences) != 2 || got.Occurrences[0].ID != "3" || got.Occurrences[1].ID != "2" {
		t.Fatalf("Poll() = %+v, want issues 3 and 2", got.Occurrences)
	}
}

// The scan stops at the first page with an issue older than the cursor,
// without reading the next one.
func TestPollStopsAtTheCursor(t *testing.T) {
	var calls atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Link", fmt.Sprintf(`<%s/repositories/1/issues?page=2>; rel="next"`, server.URL))
		respond(w, page(issueJSON(1, 1, -1, "")))
	}))
	defer server.Close()

	if _, err := poll(t, server.URL, repo("team/area")); err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("%d requests, want 1", calls.Load())
	}
}

// The next page link comes from the response: one pointing to another host
// would receive the user's token, so it is refused.
func TestPollRefusesANextPageOnAnotherHost(t *testing.T) {
	var reached atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer other.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Link", fmt.Sprintf(`<%s/steal?page=2>; rel="next"`, other.URL))
		respond(w, page(issueJSON(1, 1, 1, "")))
	}))
	defer server.Close()

	_, err := poll(t, server.URL, repo("team/area"))

	wantNodeError(t, err, node.CodeInvalidResponse, false)
	if reached.Load() {
		t.Fatal("the other host was called")
	}
}

// A Link that points to a next page, with recent issues, stops after 34
// pages: the bound keeps a looping Link from polling forever. The fake API
// has 50 pages, so that the test fails at once, instead of hanging, if the
// bound goes.
func TestPollStopsAfterTheLastAllowedPage(t *testing.T) {
	const fakePages = 50
	var calls atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := int(calls.Add(1))
		if n < fakePages {
			w.Header().Set("Link", fmt.Sprintf(`<%s/repositories/1/issues?page=%d>; rel="next"`, server.URL, n+1))
		}
		respond(w, page(issueJSON(n, n, 5, "")))
	}))
	defer server.Close()

	got, err := poll(t, server.URL, repo("team/area"))

	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if calls.Load() != 34 || len(got.Occurrences) != 34 {
		t.Fatalf("%d requests, %d occurrences, want 34 and 34", calls.Load(), len(got.Occurrences))
	}
}

// With the real client of outbound.New: a body past the size limit is a
// permanent invalid_response, and a body cut by the network is a temporary
// network_error.
func TestPollWithTheOutboundClient(t *testing.T) {
	client := outbound.New(outbound.Timeouts{Connect: time.Second, Header: time.Second, Total: 5 * time.Second})
	tests := []struct {
		name      string
		handler   http.HandlerFunc
		code      string
		retryable bool
	}{
		{
			name: "body larger than the limit",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				respond(w, `[{"title": "`+strings.Repeat("x", outbound.MaxResponseBytes)+`"}]`)
			},
			code: node.CodeInvalidResponse,
		},
		{
			name: "body cut by the network",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", "1000")
				respond(w, `[{"id": 1, "title": "cut`)
			},
			code:      node.CodeNetworkError,
			retryable: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(tt.handler)
			defer server.Close()

			_, err := registry(t, server.URL).Poll(context.Background(), issueOpened, repo("team/area"), since, node.Call{HTTP: client})

			wantNodeError(t, err, tt.code, tt.retryable)
		})
	}
}

func TestPollClassifiesTheFailures(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		header    [2]string
		body      string
		code      string
		retryable bool
	}{
		{"private or missing repository", http.StatusNotFound, [2]string{}, `{"message":"Not Found"}`, node.CodeNotFound, false},
		{"token revoked", http.StatusUnauthorized, [2]string{}, `{}`, node.CodeTokenRejected, false},
		{"rate limited", http.StatusTooManyRequests, [2]string{}, `{}`, node.CodeRateLimited, true},
		{"rate limit as a 403", http.StatusForbidden, [2]string{"X-RateLimit-Remaining", "0"}, `{}`, node.CodeRateLimited, true},
		{"secondary rate limit", http.StatusForbidden, [2]string{"Retry-After", "60"}, `{}`, node.CodeRateLimited, true},
		{"forbidden", http.StatusForbidden, [2]string{"X-RateLimit-Remaining", "4999"}, `{}`, node.CodeForbidden, false},
		{"service down", http.StatusBadGateway, [2]string{}, `bad gateway`, node.CodeServiceUnavailable, true},
		{"not json", http.StatusOK, [2]string{}, `<html>`, node.CodeInvalidResponse, false},
		{"not a list", http.StatusOK, [2]string{}, `{"message": "x"}`, node.CodeInvalidResponse, false},
		{"empty body", http.StatusOK, [2]string{}, ``, node.CodeInvalidResponse, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tt.header[0] != "" {
					w.Header().Set(tt.header[0], tt.header[1])
				}
				w.WriteHeader(tt.status)
				respond(w, tt.body)
			}))
			defer server.Close()

			_, err := poll(t, server.URL, repo("team/area"))

			wantNodeError(t, err, tt.code, tt.retryable)
		})
	}
}

// With the public_repo scope, a private repository answers 404: the message
// says so (ADR 0019).
func TestPollSaysOnlyPublicRepositoriesCanBeWatched(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	_, err := poll(t, server.URL, repo("team/secret"))

	var nodeErr *node.Error
	if !errors.As(err, &nodeErr) || !strings.Contains(nodeErr.Message, "public") {
		t.Fatalf("error = %v, want a message about public repositories", err)
	}
}

func TestValidateRepo(t *testing.T) {
	reg := registry(t, github.APIURL)
	valid := []string{"team/area", "Octo-Cat/my.repo_2", "a/b"}
	for _, name := range valid {
		if got := reg.ValidateParams(node.KindAction, issueOpened, repo(name)); len(got) != 0 {
			t.Errorf("ValidateParams(%q) = %+v, want no problem", name, got)
		}
	}
	invalid := []string{"area", "team/area/issues", "/area", "team/", "team/.", "team/..", "team/../x", "te am/area", "https://github.com/team/area"}
	for _, name := range invalid {
		got := reg.ValidateParams(node.KindAction, issueOpened, repo(name))
		if len(got) != 1 || got[0].Code != node.CodeInvalidParamValue || got[0].Path != "params.repo" {
			t.Errorf("ValidateParams(%q) = %+v, want invalid_param_value on params.repo", name, got)
		}
	}
}

func wantNodeError(t *testing.T, err error, code string, retryable bool) {
	t.Helper()
	var nodeErr *node.Error
	if !errors.As(err, &nodeErr) {
		t.Fatalf("error = %v (%T), want a *node.Error", err, err)
	}
	if nodeErr.Code != code || nodeErr.Retryable != retryable {
		t.Fatalf("error = %+v, want code %q, retryable %v", nodeErr, code, retryable)
	}
}
