package api_test

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"

	"area/server/internal/api"
	"area/server/internal/logging"
	"area/server/internal/runs"
	"area/server/internal/runs/runstest"
	"area/server/internal/subscriptions/subscriptionstest"
	"area/server/internal/workflows"
	"area/server/internal/workflows/workflowstest"
)

// runsClient is a client of a router whose history of runs is kept in
// history.
func runsClient(t *testing.T, history *runstest.Store) *client {
	flows := workflows.NewService(workflowstest.NewStore(), &fakeCatalogue{}, slog.New(slog.DiscardHandler))
	server := newServerWithRuns(webOrigin, &fakeLinker{}, subscriptionstest.NewStore(), flows, &fakeAbout{}, history)
	return &client{t: t, router: api.NewRouter(logging.New(io.Discard, slog.LevelInfo), server)}
}

// runStart is the date of the first run of these tests.
var runStart = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// addRun records a run of workflowID for userID, created i seconds after
// runStart, and returns its id. A run over ends a minute after it was
// created.
func addRun(history *runstest.Store, userID, workflowID uuid.UUID, i int, status string) uuid.UUID {
	id := uuid.New()
	created := runStart.Add(time.Duration(i) * time.Second)
	var finished *time.Time
	if status == "succeeded" || status == "failed" || status == "ignored" {
		end := created.Add(time.Minute)
		finished = &end
	}
	history.Add(userID, runs.Run{Summary: runs.Summary{
		ID: id, WorkflowID: workflowID, WorkflowName: "Bugs", Status: status, CreatedAt: created, FinishedAt: finished,
	}, TriggerType: "chat.mentioned", TriggerOutputs: map[string]any{}, Steps: []runs.Step{}})
	return id
}

// runPage is the part of a RunPage answer that these tests read.
type runPage struct {
	Items []struct {
		ID         uuid.UUID `json:"id"`
		WorkflowID uuid.UUID `json:"workflow_id"`
		Status     string    `json:"status"`
		FinishedAt *string   `json:"finished_at"`
	} `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

func wantRunPage(t *testing.T, recorder *httptest.ResponseRecorder) runPage {
	t.Helper()
	var page runPage
	if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &page) != nil {
		t.Fatalf("got %d %s, want 200 with a page of runs", recorder.Code, recorder.Body)
	}
	return page
}

// wantContractSchema fails unless the body of recorder follows the schema
// name of the contract, so that the server and its description cannot
// diverge.
func wantContractSchema(t *testing.T, recorder *httptest.ResponseRecorder, name string) {
	t.Helper()
	contract, err := openapi3.NewLoader().LoadFromFile("../../../contracts/openapi.yaml")
	if err != nil {
		t.Fatalf("load the contract: %v", err)
	}
	var body any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if err := contract.Components.Schemas[name].Value.VisitJSON(body); err != nil {
		t.Fatalf("answer does not follow the %s schema of the contract: %v\n%s", name, err, recorder.Body)
	}
}

// The criterion of #73: the history is read page by page, the latest first,
// with the cursor of the previous page.
func TestListRunsPagesThroughTheHistory(t *testing.T) {
	history := runstest.NewStore()
	c := runsClient(t, history)
	session := c.webSession()
	user := c.userID(session)
	flow := uuid.New()
	oldest := addRun(history, user, flow, 0, "succeeded")
	middle := addRun(history, user, flow, 1, "failed")
	latest := addRun(history, user, flow, 2, "running")

	first := c.do(http.MethodGet, "/api/runs?limit=2", "", session...)
	wantContractSchema(t, first, "RunPage")
	page := wantRunPage(t, first)
	if len(page.Items) != 2 || page.Items[0].ID != latest || page.Items[1].ID != middle || page.NextCursor == nil {
		t.Fatalf("first page = %+v, want the 2 latest runs and a next cursor", page)
	}
	if page.Items[0].FinishedAt != nil || page.Items[1].FinishedAt == nil || *page.Items[1].FinishedAt != "2026-12-15T09:01:01Z" {
		t.Fatalf("first page = %+v, want no finished_at for the running run, and the end of the failed one", page)
	}
	second := c.do(http.MethodGet, "/api/runs?limit=2&cursor="+*page.NextCursor, "", session...)
	wantContractSchema(t, second, "RunPage")
	page = wantRunPage(t, second)

	if len(page.Items) != 1 || page.Items[0].ID != oldest || page.NextCursor != nil {
		t.Fatalf("second page = %+v, want the oldest run and no next cursor", page)
	}
	if strings.Contains(second.Body.String(), "next_cursor") {
		t.Fatalf("last page = %s, want next_cursor left out", second.Body)
	}
}

func TestListRunsFiltersByWorkflowAndStatus(t *testing.T) {
	history := runstest.NewStore()
	c := runsClient(t, history)
	session := c.webSession()
	user := c.userID(session)
	flow, other := uuid.New(), uuid.New()
	kept := addRun(history, user, flow, 0, "failed")
	addRun(history, user, flow, 1, "succeeded")
	addRun(history, user, other, 2, "failed")

	page := wantRunPage(t, c.do(http.MethodGet, "/api/runs?status=failed&workflow_id="+flow.String(), "", session...))

	if len(page.Items) != 1 || page.Items[0].ID != kept {
		t.Fatalf("page = %+v, want only the failed run of the workflow", page)
	}
}

// A user sees only their runs: another user's workflow gives an empty page,
// another user's run is not found, as an unknown one.
func TestRunsAreSeenOnlyByTheirOwner(t *testing.T) {
	history := runstest.NewStore()
	c := runsClient(t, history)
	owner := c.webSession()
	flow := uuid.New()
	id := addRun(history, c.userID(owner), flow, 0, "succeeded")
	c.register("bob@example.com", password)
	other := bearer(c.mobileLogin("bob@example.com", password))

	empty := c.do(http.MethodGet, "/api/runs?workflow_id="+flow.String(), "", other...)
	wantContractSchema(t, empty, "RunPage")
	if page := wantRunPage(t, empty); len(page.Items) != 0 || page.NextCursor != nil {
		t.Fatalf("bob's page = %+v, want no run", page)
	}
	if got := empty.Body.String(); !strings.Contains(got, `"items":[]`) {
		t.Fatalf("empty page = %s, want items as an empty list, not null", got)
	}
	wantAPIError(t, c.do(http.MethodGet, "/api/runs/"+id.String(), "", other...), http.StatusNotFound, "not_found")
	wantAPIError(t, c.do(http.MethodGet, "/api/runs/"+uuid.NewString(), "", owner...), http.StatusNotFound, "not_found")
}

func TestListRunsRejectsWhatTheContractRefuses(t *testing.T) {
	c := runsClient(t, runstest.NewStore())
	session := c.webSession()
	for query, parameter := range map[string]string{
		"limit=0":          "limit",
		"limit=101":        "limit",
		"status=lost":      "status",
		"cursor=nope":      "cursor",
		"workflow_id=nope": "workflow_id",
	} {
		t.Run(query, func(t *testing.T) {
			recorder := c.do(http.MethodGet, "/api/runs?"+query, "", session...)
			wantAPIError(t, recorder, http.StatusBadRequest, "invalid_request")
			if _, message := apiError(t, recorder); message != "invalid parameter "+parameter {
				t.Fatalf("message = %q, want it to name %s", message, parameter)
			}
		})
	}
}

func TestGetRunRejectsAnIDThatIsNotAUUID(t *testing.T) {
	c := runsClient(t, runstest.NewStore())

	recorder := c.do(http.MethodGet, "/api/runs/nope", "", c.webSession()...)

	wantAPIError(t, recorder, http.StatusBadRequest, "invalid_request")
	if _, message := apiError(t, recorder); message != "invalid parameter run_id" {
		t.Fatalf("message = %q, want it to name run_id", message)
	}
}

func TestListRunsAcceptsTheBoundsOfTheLimit(t *testing.T) {
	history := runstest.NewStore()
	c := runsClient(t, history)
	session := c.webSession()
	user := c.userID(session)
	for i := range 101 {
		addRun(history, user, uuid.Nil, i, "succeeded")
	}

	for query, want := range map[string]int{"limit=1": 1, "limit=100": 100, "": 50} {
		page := wantRunPage(t, c.do(http.MethodGet, "/api/runs?"+query, "", session...))
		if len(page.Items) != want || page.NextCursor == nil {
			t.Fatalf("%q: %d runs, cursor %v, want %d runs and a next page", query, len(page.Items), page.NextCursor, want)
		}
	}
}

func TestRunsNeedASession(t *testing.T) {
	c := runsClient(t, runstest.NewStore())

	wantAPIError(t, c.do(http.MethodGet, "/api/runs", ""), http.StatusUnauthorized, "unauthenticated")
	wantAPIError(t, c.do(http.MethodGet, "/api/runs/"+uuid.NewString(), ""), http.StatusUnauthorized, "unauthenticated")
}

func TestRunsHideTheErrorsOfTheStore(t *testing.T) {
	history := runstest.NewStore()
	c := runsClient(t, history)
	session := c.webSession()
	history.Err = errors.New("password authentication failed for user area_api")

	for _, path := range []string{"/api/runs", "/api/runs/" + uuid.NewString()} {
		recorder := c.do(http.MethodGet, path, "", session...)
		wantAPIError(t, recorder, http.StatusInternalServerError, "internal_error")
		if strings.Contains(recorder.Body.String(), "area_api") {
			t.Fatalf("%s: answer %s leaks the error of the store", path, recorder.Body)
		}
	}
}

// GetRun returns the run with its steps, as the contract describes them: a
// field that does not apply is left out, never null.
func TestGetRunReturnsItsSteps(t *testing.T) {
	history := runstest.NewStore()
	c := runsClient(t, history)
	session := c.webSession()
	user := c.userID(session)
	id, flow := uuid.New(), uuid.New()
	at := func(s int) *time.Time { d := runStart.Add(time.Duration(s) * time.Second); return &d }
	ptr := func(s string) *string { return &s }
	missing := false
	history.Add(user, runs.Run{
		Summary: runs.Summary{
			ID: id, WorkflowID: flow, WorkflowName: "Bugs", Status: "failed", CreatedAt: runStart, FinishedAt: at(9),
		},
		TriggerType:    "chat.mentioned",
		TriggerOutputs: map[string]any{"title": "Crash", "labels": []any{"bug"}},
		Steps: []runs.Step{
			{
				NodeID: "node_1", Kind: "reaction", NodeType: ptr("notes.write"), Status: "succeeded", Attempts: 1,
				StartedAt: at(1), FinishedAt: at(2), Outputs: map[string]any{"note_id": "n-1"},
				MissingValues: []string{"trigger.body"},
			},
			{
				NodeID: "node_2", Kind: "condition", Status: "succeeded", Attempts: 1, StartedAt: at(2), FinishedAt: at(2),
				MissingValues: []string{}, Branch: ptr("then"), LeftMissing: &missing,
			},
			{
				NodeID: "node_3", Kind: "reaction", NodeType: ptr("chat.post"), Status: "failed", Attempts: 3,
				StartedAt: at(3), FinishedAt: at(9), MissingValues: []string{},
				Error: &runs.StepError{Code: "rate_limited", Message: "too many requests"},
			},
			{NodeID: "node_4", Kind: "reaction", NodeType: ptr("chat.post"), Status: "skipped", MissingValues: []string{}},
		},
	})

	recorder := c.do(http.MethodGet, "/api/runs/"+id.String(), "", session...)
	if recorder.Code != http.StatusOK {
		t.Fatalf("got %d %s, want 200", recorder.Code, recorder.Body)
	}
	wantContractSchema(t, recorder, "Run")
	var got struct {
		WorkflowName   string                       `json:"workflow_name"`
		TriggerOutputs map[string]any               `json:"trigger_outputs"`
		Steps          []map[string]json.RawMessage `json:"steps"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil || got.WorkflowName != "Bugs" ||
		got.TriggerOutputs["title"] != "Crash" || len(got.Steps) != 4 {
		t.Fatalf("run = %s, want the run of Bugs with its 4 steps", recorder.Body)
	}
	for i, want := range []string{
		`node_id kind node_type status attempts started_at finished_at outputs missing_values`,
		`node_id kind status attempts started_at finished_at branch left_missing`,
		`node_id kind node_type status attempts started_at finished_at error`,
		`node_id kind node_type status attempts`,
	} {
		if keys := strings.Fields(want); len(got.Steps[i]) != len(keys) {
			t.Fatalf("steps[%d] = %v, want exactly the fields %v", i, keysOf(got.Steps[i]), keys)
		}
		for _, key := range strings.Fields(want) {
			if _, ok := got.Steps[i][key]; !ok {
				t.Fatalf("steps[%d] = %v, want the field %s", i, keysOf(got.Steps[i]), key)
			}
		}
	}
	if branch := string(got.Steps[1]["branch"]); branch != `"then"` {
		t.Fatalf("steps[1].branch = %s, want then", branch)
	}
	if e := string(got.Steps[2]["error"]); e != `{"code":"rate_limited","message":"too many requests"}` {
		t.Fatalf("steps[2].error = %s, want the code and message of the failure", e)
	}
}

func keysOf(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
