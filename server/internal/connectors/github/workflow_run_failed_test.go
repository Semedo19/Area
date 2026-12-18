package github_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"area/server/internal/node"
)

const runFailed = "github.workflow_run_failed"

// runJSON is one item of GET /repos/{owner}/{repo}/actions/runs, with the
// fields the Action reads, created at the given minute from since and ended
// at the other one.
func runJSON(id int, conclusion string, createdMin, endedMin int) string {
	at := func(m int) string { return since.Add(time.Duration(m) * time.Minute).Format(time.RFC3339) }
	return fmt.Sprintf(`{"id": %d, "name": "Server", "display_title": "fix(server): x", "head_branch": "main",
		"head_sha": "abc123", "status": "completed", "conclusion": %q,
		"html_url": "https://github.com/team/area/actions/runs/%d", "created_at": %q, "updated_at": %q,
		"actor": {"login": "octocat"}, "repository": {"id": 1, "full_name": "team/area"},
		"head_repository": {"id": 1, "full_name": "team/area"}}`,
		id, conclusion, id, at(createdMin), at(endedMin))
}

func runList(items ...string) string {
	return fmt.Sprintf(`{"total_count": %d, "workflow_runs": [%s]}`, len(items), strings.Join(items, ","))
}

func pollRuns(t *testing.T, apiURL string, params map[string]any) (node.PollResult, error) {
	t.Helper()
	return registry(t, apiURL).Poll(context.Background(), runFailed, params, since, node.Call{HTTP: http.DefaultClient})
}

func TestPollRunsPublishesTheFailedRuns(t *testing.T) {
	var path string
	var query url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.Path, r.URL.Query()
		respond(w, runList(runJSON(9, "failure", 2, 6)))
	}))
	defer server.Close()

	got, err := pollRuns(t, server.URL, repo("team/area"))

	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	wantQuery := url.Values{
		"status": {"completed"}, "created": {">=2026-12-10T10:00:00Z"},
		"exclude_pull_requests": {"true"}, "per_page": {"100"},
	}
	if path != "/repos/team/area/actions/runs" || !reflect.DeepEqual(query, wantQuery) {
		t.Errorf("request = %s?%v", path, query)
	}
	want := []node.Occurrence{{ID: "9", At: since.Add(6 * time.Minute), Outputs: node.Values{
		"workflow": "Server", "title": "fix(server): x", "branch": "main", "commit": "abc123",
		"author": "octocat", "conclusion": "failure", "url": "https://github.com/team/area/actions/runs/9",
		"repo": "team/area",
	}}}
	if !reflect.DeepEqual(got.Occurrences, want) || len(got.Rejected) != 0 {
		t.Fatalf("Poll() = %+v, want %+v", got, want)
	}
}

// failure, timed_out and startup_failure break the CI; the other conclusions
// do not, cancelled included.
func TestPollRunsKeepsOnlyTheFailedConclusions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		respond(w, runList(
			runJSON(1, "failure", 1, 2), runJSON(2, "timed_out", 1, 2), runJSON(3, "startup_failure", 1, 2),
			runJSON(4, "success", 1, 2), runJSON(5, "cancelled", 1, 2), runJSON(6, "skipped", 1, 2),
			runJSON(7, "neutral", 1, 2), runJSON(8, "action_required", 1, 2), runJSON(9, "stale", 1, 2),
		))
	}))
	defer server.Close()

	got, err := pollRuns(t, server.URL, repo("team/area"))

	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	var ids []string
	for _, occ := range got.Occurrences {
		ids = append(ids, occ.ID)
	}
	if want := []string{"1", "2", "3"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("occurrences %v, want %v", ids, want)
	}
}

// A run created before the cursor that fails after it is found; a run that
// failed before the cursor was found by an earlier poll.
func TestPollRunsDatesAFailureByTheEndOfItsRun(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		respond(w, runList(runJSON(2, "failure", -300, 3), runJSON(1, "failure", -300, -1)))
	}))
	defer server.Close()

	got, err := pollRuns(t, server.URL, repo("team/area"))

	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if len(got.Occurrences) != 1 || got.Occurrences[0].ID != "2" || !got.Occurrences[0].At.Equal(since.Add(3*time.Minute)) {
		t.Fatalf("Poll() = %+v, want run 2, dated by its end", got.Occurrences)
	}
}

func TestPollRunsFiltersOnTheBranch(t *testing.T) {
	var branch string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		branch = r.URL.Query().Get("branch")
		respond(w, runList())
	}))
	defer server.Close()

	params := map[string]any{"repo": "team/area", "branch": "release/1.0"}
	if _, err := pollRuns(t, server.URL, params); err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if branch != "release/1.0" {
		t.Fatalf("branch = %q, want release/1.0", branch)
	}
}

// A run without a branch leaves the optional key missing.
func TestPollRunsLeavesOutAMissingBranch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		respond(w, runList(strings.Replace(runJSON(1, "failure", 1, 2), `"head_branch": "main"`, `"head_branch": null`, 1)))
	}))
	defer server.Close()

	got, err := pollRuns(t, server.URL, repo("team/area"))

	if err != nil || len(got.Occurrences) != 1 {
		t.Fatalf("Poll() = %+v, %v", got, err)
	}
	if _, present := got.Occurrences[0].Outputs["branch"]; present {
		t.Fatalf("branch = %v, want it missing", got.Occurrences[0].Outputs["branch"])
	}
}

// Every page of the lookback window is read: the list is sorted by creation,
// so a failure can sit on any page.
func TestPollRunsReadsEveryPage(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			respond(w, runList(runJSON(1, "failure", -600, 4)))
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s/repositories/1/actions/runs?page=2>; rel="next"`, server.URL))
		respond(w, runList(runJSON(2, "success", 1, 2)))
	}))
	defer server.Close()

	got, err := pollRuns(t, server.URL, repo("team/area"))

	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if len(got.Occurrences) != 1 || got.Occurrences[0].ID != "1" {
		t.Fatalf("Poll() = %+v, want run 1 of page 2", got.Occurrences)
	}
}

// A poll reads 3 pages at most, the newest runs, to end within its timeout:
// it succeeds with them, so that the scheduler moves the cursor on.
func TestPollRunsStopsAfterTheLastAllowedPage(t *testing.T) {
	const fakePages = 50
	var calls atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := int(calls.Add(1))
		if n < fakePages {
			w.Header().Set("Link", fmt.Sprintf(`<%s/repositories/1/actions/runs?page=%d>; rel="next"`, server.URL, n+1))
		}
		respond(w, runList(runJSON(n, "failure", 1, 2)))
	}))
	defer server.Close()

	got, err := pollRuns(t, server.URL, repo("team/area"))

	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if calls.Load() != 3 || len(got.Occurrences) != 3 || got.Occurrences[2].ID != "3" {
		t.Fatalf("%d requests, occurrences %+v, want 3 requests and runs 1 to 3", calls.Load(), got.Occurrences)
	}
}

// A pull request from a fork runs with the fork's branch as head_branch,
// here its main: with a branch, only the runs of the watched repository
// count; without one, every failed run does. The repositories are compared by
// id: a repository renamed since the workflow was saved still counts.
func TestPollRunsLeavesOutTheForksOnlyWithABranch(t *testing.T) {
	fromFork := strings.Replace(runJSON(2, "failure", 1, 2),
		`"head_repository": {"id": 1, "full_name": "team/area"}`, `"head_repository": {"id": 7, "full_name": "stranger/area"}`, 1)
	renamed := strings.ReplaceAll(runJSON(1, "failure", 1, 2), `"full_name": "team/area"`, `"full_name": "team/area-renamed"`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		respond(w, runList(fromFork, renamed))
	}))
	defer server.Close()

	tests := []struct {
		name   string
		params map[string]any
		want   []string
	}{
		{"with a branch", map[string]any{"repo": "team/area", "branch": "main"}, []string{"1"}},
		{"without a branch", repo("team/area"), []string{"2", "1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := pollRuns(t, server.URL, tt.params)

			if err != nil {
				t.Fatalf("Poll() error = %v", err)
			}
			var ids []string
			for _, occ := range got.Occurrences {
				ids = append(ids, occ.ID)
			}
			if !reflect.DeepEqual(ids, tt.want) {
				t.Fatalf("occurrences %v, want %v", ids, tt.want)
			}
		})
	}
}

// Without the id of either repository, a run cannot be told from a fork's:
// with a branch, it is left out.
func TestPollRunsLeavesOutARunWithoutRepositoryIDsWithABranch(t *testing.T) {
	noIDs := strings.ReplaceAll(runJSON(5, "failure", 1, 2), `"id": 1, `, ``)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		respond(w, runList(noIDs))
	}))
	defer server.Close()

	got, err := pollRuns(t, server.URL, map[string]any{"repo": "team/area", "branch": "main"})

	if err != nil || len(got.Occurrences) != 0 || len(got.Rejected) != 0 {
		t.Fatalf("Poll() = %+v, %v, want no occurrence and no rejection", got, err)
	}
}

func TestPollRunsRefusesANextPageOnAnotherHost(t *testing.T) {
	var reached atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer other.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Link", fmt.Sprintf(`<%s/steal?page=2>; rel="next"`, other.URL))
		respond(w, runList(runJSON(1, "failure", 1, 2)))
	}))
	defer server.Close()

	_, err := pollRuns(t, server.URL, repo("team/area"))

	wantNodeError(t, err, node.CodeInvalidResponse, false)
	if reached.Load() {
		t.Fatal("the other host was called")
	}
}

func TestPollRunsClassifiesTheFailures(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		code      string
		retryable bool
	}{
		{"private or missing repository", http.StatusNotFound, `{"message":"Not Found"}`, node.CodeNotFound, false},
		{"token revoked", http.StatusUnauthorized, `{}`, node.CodeTokenRejected, false},
		{"service down", http.StatusBadGateway, `bad gateway`, node.CodeServiceUnavailable, true},
		{"not json", http.StatusOK, `<html>`, node.CodeInvalidResponse, false},
		{"a list instead of an object", http.StatusOK, `[]`, node.CodeInvalidResponse, false},
		{"no workflow_runs", http.StatusOK, `{"total_count": 0}`, node.CodeInvalidResponse, false},
		{"empty body", http.StatusOK, ``, node.CodeInvalidResponse, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				respond(w, tt.body)
			}))
			defer server.Close()

			_, err := pollRuns(t, server.URL, repo("team/area"))

			wantNodeError(t, err, tt.code, tt.retryable)
		})
	}
}

func TestValidateRunBranch(t *testing.T) {
	reg := registry(t, "http://unused")
	for _, branch := range []string{"main", "release/1.0", "feat/84-x", ""} {
		params := map[string]any{"repo": "team/area", "branch": branch}
		if got := reg.ValidateParams(node.KindAction, runFailed, params); len(got) != 0 {
			t.Errorf("ValidateParams(%q) = %+v, want no problem", branch, got)
		}
	}
	for _, branch := range []string{"my branch", "a..b~1", "x:y", "a\tb", strings.Repeat("b", 256)} {
		params := map[string]any{"repo": "team/area", "branch": branch}
		got := reg.ValidateParams(node.KindAction, runFailed, params)
		if len(got) != 1 || got[0].Code != node.CodeInvalidParamValue || got[0].Path != "params.branch" {
			t.Errorf("ValidateParams(%q) = %+v, want invalid_param_value on params.branch", branch, got)
		}
	}
}
