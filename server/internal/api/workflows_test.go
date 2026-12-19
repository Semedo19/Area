package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"area/server/internal/api"
	"area/server/internal/connectorsclient"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/logging"
	"area/server/internal/subscriptions/subscriptionstest"
	"area/server/internal/workflows"
	"area/server/internal/workflows/workflowstest"
)

// fakeCatalogue stands in for the connectors (ADR 0023). It knows the Action
// chat.mentioned and the REActions chat.post and notes.write, finds no other
// problem, and lists the service of each known node.
type fakeCatalogue struct {
	err error
}

var catalogueKinds = map[string]string{"chat.mentioned": "action", "chat.post": "reaction", "notes.write": "reaction"}

func (f *fakeCatalogue) ValidateWorkflow(_ context.Context, request connectorsapi.WorkflowValidationRequest) (connectorsapi.WorkflowValidation, error) {
	answer := connectorsapi.WorkflowValidation{
		Problems: []connectorsapi.WorkflowProblem{}, NodeSubscriptions: []connectorsapi.NodeSubscription{},
	}
	if f.err != nil {
		return answer, f.err
	}
	check := func(id, kind, typeID string) {
		if catalogueKinds[typeID] != kind {
			answer.Problems = append(answer.Problems, connectorsapi.WorkflowProblem{
				Code: connectorsapi.WorkflowProblemCodeUnknownNodeType, Path: id + ".type",
			})
			return
		}
		service, _, _ := strings.Cut(typeID, ".")
		answer.NodeSubscriptions = append(answer.NodeSubscriptions, connectorsapi.NodeSubscription{Node: id, Service: service})
	}
	check("trigger", "action", request.Trigger.Type)
	reactions := request.Reactions
	if c := request.Condition; c != nil {
		reactions = slices.Concat(reactions, c.ThenReactions, c.ElseReactions)
	}
	for _, r := range reactions {
		check(r.Id, "reaction", r.Type)
	}
	return answer, nil
}

// workflowClient is a client of a router whose workflows are kept in store
// and checked by catalogue.
func workflowClient(t *testing.T, store *workflowstest.Store, catalogue *fakeCatalogue) *client {
	flows := workflows.NewService(store, catalogue, slog.New(slog.DiscardHandler))
	server := newServerWithWorkflows(webOrigin, &fakeLinker{}, subscriptionstest.NewStore(), flows)
	return &client{t: t, router: api.NewRouter(logging.New(io.Discard, slog.LevelInfo), server)}
}

// userID returns the id of the account of a session.
func (c *client) userID(session []string) uuid.UUID {
	c.t.Helper()
	recorder := c.do(http.MethodGet, "/api/me", "", session...)
	var me struct {
		ID uuid.UUID `json:"id"`
	}
	if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &me) != nil {
		c.t.Fatalf("me: got %d %s", recorder.Code, recorder.Body)
	}
	return me.ID
}

// workflow is the part of a Workflow answer that these tests read.
type workflow struct {
	ID          string `json:"id"`
	Version     int    `json:"version"`
	Active      bool   `json:"active"`
	Paused      bool   `json:"paused"`
	PausePolicy string `json:"pause_policy"`
	NextNodeSeq int    `json:"next_node_seq"`
	Trigger     struct {
		Params map[string]any `json:"params"`
	} `json:"trigger"`
	Reactions []json.RawMessage `json:"reactions"`
	Condition *struct {
		ID            string            `json:"id"`
		ThenReactions []json.RawMessage `json:"then_reactions"`
		ElseReactions []json.RawMessage `json:"else_reactions"`
	} `json:"condition"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// wantWorkflow checks the status of an answer and decodes its workflow.
func wantWorkflow(t *testing.T, recorder *httptest.ResponseRecorder, status int) workflow {
	t.Helper()
	var w workflow
	if recorder.Code != status || json.Unmarshal(recorder.Body.Bytes(), &w) != nil {
		t.Fatalf("got %d %s, want %d with a workflow", recorder.Code, recorder.Body, status)
	}
	return w
}

// validationCodes checks a 422 answer and returns its errors, as code@path.
func validationCodes(t *testing.T, recorder *httptest.ResponseRecorder) []string {
	t.Helper()
	var body struct {
		Errors []struct {
			Code string `json:"code"`
			Path string `json:"path"`
		} `json:"errors"`
	}
	if recorder.Code != http.StatusUnprocessableEntity || json.Unmarshal(recorder.Body.Bytes(), &body) != nil {
		t.Fatalf("got %d %s, want 422 with the errors", recorder.Code, recorder.Body)
	}
	var codes []string
	for _, e := range body.Errors {
		codes = append(codes, e.Code+"@"+e.Path)
	}
	return codes
}

// mvpBody is the MVP workflow (ADR 0007), as a client sends it, with an
// empty optional parameter.
const mvpBody = `{
	"name": "Bugs",
	"trigger": {"type": "chat.mentioned", "params": {"channel": "general", "since": ""}},
	"reactions": [],
	"condition": {"id": "node_1", "params": {"left": "{{ trigger.tags }}", "operator": "contains", "right": "bug"},
		"then_reactions": [
			{"id": "node_2", "type": "chat.post", "params": {"text": "{{ trigger.text }}"}},
			{"id": "node_3", "type": "notes.write", "params": {}}],
		"else_reactions": [{"id": "node_4", "type": "chat.post", "params": {"text": "not a bug"}}]}
}`

// mvpServicesNotLinked are the errors of the activation of mvpBody by a user
// who linked no service: one for each of its nodes but the condition, which
// uses none.
var mvpServicesNotLinked = []string{
	"service_not_linked@trigger.type", "service_not_linked@node_2.type",
	"service_not_linked@node_3.type", "service_not_linked@node_4.type",
}

func TestAWorkflowFromCreationToDeletion(t *testing.T) {
	store := workflowstest.NewStore()
	c := workflowClient(t, store, &fakeCatalogue{})
	session := c.webSession()

	created := wantWorkflow(t, c.do(http.MethodPost, "/api/workflows", mvpBody, session...), http.StatusCreated)
	if created.Version != 1 || created.Active || created.Paused || created.PausePolicy != "process" || created.NextNodeSeq != 5 ||
		created.CreatedAt != created.UpdatedAt || created.Condition == nil || len(created.Condition.ThenReactions) != 2 {
		t.Fatalf("created = %+v, want version 1, inactive, process, next node 5, with its condition", created)
	}
	if _, kept := created.Trigger.Params["since"]; kept || created.Reactions == nil {
		t.Fatalf("created = %+v, want the empty parameter removed, and an empty main chain", created)
	}
	path := "/api/workflows/" + created.ID
	if got := wantWorkflow(t, c.do(http.MethodGet, path, "", session...), http.StatusOK); got.ID != created.ID {
		t.Fatalf("get: %+v, want the created workflow", got)
	}

	// Activation needs every service of the workflow linked.
	codes := validationCodes(t, c.do(http.MethodPost, path+"/activate", "", session...))
	if !slices.Equal(codes, mvpServicesNotLinked) {
		t.Fatalf("activate without subscriptions: %v", codes)
	}
	user := c.userID(session)
	store.SetSubscription(user, "chat", "active")
	store.SetSubscription(user, "notes", "needs_reconnect")
	active := wantWorkflow(t, c.do(http.MethodPost, path+"/activate", "", session...), http.StatusOK)
	if !active.Active || !active.Paused {
		t.Fatalf("activated: %+v, want it active, paused until notes is reconnected", active)
	}

	wantAPIError(t, c.do(http.MethodPut, path, `{"version": 1, `+mvpBody[1:], session...), http.StatusConflict, "workflow_active")
	wantAPIError(t, c.do(http.MethodDelete, path, "", session...), http.StatusConflict, "workflow_active")
	// The pause policy changes at any time (ADR 0007).
	ignore := wantWorkflow(t, c.do(http.MethodPut, path+"/pause-policy", `{"pause_policy": "ignore"}`, session...), http.StatusOK)
	if ignore.PausePolicy != "ignore" || ignore.Version != 1 {
		t.Fatalf("pause policy: %+v, want ignore, the definition untouched", ignore)
	}
	if inactive := wantWorkflow(t, c.do(http.MethodPost, path+"/deactivate", "", session...), http.StatusOK); inactive.Active {
		t.Fatalf("deactivated: %+v, want it inactive", inactive)
	}

	wantAPIError(t, c.do(http.MethodPut, path, `{"version": 7, `+mvpBody[1:], session...), http.StatusConflict, "workflow_modified")
	updated := wantWorkflow(t, c.do(http.MethodPut, path, `{"version": 1, `+mvpBody[1:], session...), http.StatusOK)
	if updated.Version != 2 || updated.UpdatedAt == created.UpdatedAt || updated.CreatedAt != created.CreatedAt {
		t.Fatalf("updated: %+v, want version 2 and a new updated_at", updated)
	}

	if got := c.do(http.MethodDelete, path, "", session...); got.Code != http.StatusNoContent {
		t.Fatalf("delete: got %d %s, want 204", got.Code, got.Body)
	}
	wantAPIError(t, c.do(http.MethodGet, path, "", session...), http.StatusNotFound, "not_found")
}

// The criterion of #42: every request is limited to the workflows of the
// user of the session, on the web and on the mobile.
func TestAWorkflowIsSeenOnlyByItsOwner(t *testing.T) {
	c := workflowClient(t, workflowstest.NewStore(), &fakeCatalogue{})
	owner := c.webSession()
	c.register("bob@example.com", password)
	other := bearer(c.mobileLogin("bob@example.com", password))
	created := wantWorkflow(t, c.do(http.MethodPost, "/api/workflows", mvpBody, owner...), http.StatusCreated)
	path := "/api/workflows/" + created.ID

	for _, call := range []struct{ method, path, body string }{
		{http.MethodGet, path, ""},
		{http.MethodPut, path, `{"version": 1, ` + mvpBody[1:]},
		{http.MethodDelete, path, ""},
		{http.MethodPost, path + "/activate", ""},
		{http.MethodPost, path + "/deactivate", ""},
		{http.MethodPut, path + "/pause-policy", `{"pause_policy": "ignore"}`},
	} {
		wantAPIError(t, c.do(call.method, call.path, call.body, other...), http.StatusNotFound, "not_found")
	}
	if list := c.do(http.MethodGet, "/api/workflows", "", other...); list.Code != http.StatusOK || strings.TrimSpace(list.Body.String()) != "[]" {
		t.Fatalf("list of the other user: got %d %s, want 200 with no workflow", list.Code, list.Body)
	}
	if list := c.do(http.MethodGet, "/api/workflows", "", owner...); !strings.Contains(list.Body.String(), created.ID) {
		t.Fatalf("list of the owner: %s, want the workflow", list.Body)
	}
}

// The criterion of #42: the shapes that the subject forbids are refused when
// a workflow is saved. Two conditions or a branch that joins the main chain
// cannot be written in the tree of the contract; a client that tries gets
// every error at once.
func TestCreateRefusesTheShapesTheSubjectForbids(t *testing.T) {
	c := workflowClient(t, workflowstest.NewStore(), &fakeCatalogue{})
	session := c.webSession()
	tests := []struct {
		name, body string
		want       []string
	}{
		{"a second condition in the main chain", `{"name": "two", "trigger": {"type": "chat.mentioned", "params": {}},
			"reactions": [{"id": "node_1", "params": {"left": "{{ trigger.text }}", "operator": "is_empty"}}],
			"condition": {"id": "node_2", "params": {"left": "{{ trigger.tags }}", "operator": "is_empty"},
				"then_reactions": [{"id": "node_3", "type": "chat.post", "params": {}}], "else_reactions": []}}`,
			[]string{"unknown_node_type@node_1.type"}},
		{"a branch that goes back to the main chain", `{"name": "merge", "trigger": {"type": "chat.mentioned", "params": {}},
			"reactions": [{"id": "node_1", "type": "chat.post", "params": {}}],
			"condition": {"id": "node_2", "params": {"left": "{{ trigger.tags }}", "operator": "is_empty"},
				"then_reactions": [{"id": "node_1", "type": "chat.post", "params": {}}], "else_reactions": []}}`,
			[]string{"duplicate_node_id@node_1.id"}},
		{"no reaction and two empty branches", `{"name": "", "trigger": {"type": "chat.mentioned", "params": {}},
			"reactions": [], "condition": {"id": "node_1", "params": {"left": "{{ trigger.tags }}", "operator": "is_empty"},
				"then_reactions": [], "else_reactions": []}}`,
			[]string{"name_empty@name", "no_reaction@reactions", "both_branches_empty@node_1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			codes := validationCodes(t, c.do(http.MethodPost, "/api/workflows", tt.body, session...))

			if !slices.Equal(codes, tt.want) {
				t.Fatalf("errors = %v, want %v", codes, tt.want)
			}
		})
	}
	if list := c.do(http.MethodGet, "/api/workflows", "", session...); strings.TrimSpace(list.Body.String()) != "[]" {
		t.Fatalf("list: %s, want nothing recorded", list.Body)
	}
}

func TestCreateAnswersWhatTheConnectorsSay(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"unreachable", connectorsclient.ErrUnreachable, http.StatusServiceUnavailable, "connectors_unavailable"},
		{"too large to check", connectorsclient.ErrTooLarge, http.StatusBadRequest, "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := workflowClient(t, workflowstest.NewStore(), &fakeCatalogue{err: tt.err})

			wantAPIError(t, c.do(http.MethodPost, "/api/workflows", mvpBody, c.webSession()...), tt.status, tt.code)
		})
	}
}

func TestUpdateAndDeleteWaitForTheRunsToEnd(t *testing.T) {
	store := workflowstest.NewStore()
	c := workflowClient(t, store, &fakeCatalogue{})
	session := c.webSession()
	created := wantWorkflow(t, c.do(http.MethodPost, "/api/workflows", mvpBody, session...), http.StatusCreated)
	store.SetRunning(uuid.MustParse(created.ID), true)
	path := "/api/workflows/" + created.ID

	wantAPIError(t, c.do(http.MethodPut, path, `{"version": 1, `+mvpBody[1:], session...), http.StatusConflict, "workflow_has_running_runs")
	wantAPIError(t, c.do(http.MethodDelete, path, "", session...), http.StatusConflict, "workflow_has_running_runs")
}

func TestSetPausePolicyRefusesAnUnknownOne(t *testing.T) {
	c := workflowClient(t, workflowstest.NewStore(), &fakeCatalogue{})
	session := c.webSession()
	created := wantWorkflow(t, c.do(http.MethodPost, "/api/workflows", mvpBody, session...), http.StatusCreated)

	got := c.do(http.MethodPut, "/api/workflows/"+created.ID+"/pause-policy", `{"pause_policy": "later"}`, session...)

	wantAPIError(t, got, http.StatusBadRequest, "invalid_request")
}

func TestCreateRefusesTheNULCharacter(t *testing.T) {
	c := workflowClient(t, workflowstest.NewStore(), &fakeCatalogue{})

	// The JSON escape \u0000, which a client may send.
	got := c.do(http.MethodPost, "/api/workflows", strings.Replace(mvpBody, `"Bugs"`, `"Bu\u0000gs"`, 1), c.webSession()...)

	wantAPIError(t, got, http.StatusBadRequest, "invalid_request")
}
