package api_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"area/server/internal/api"
	"area/server/internal/auth"
	"area/server/internal/auth/authtest"
	"area/server/internal/database/databasetest"
	"area/server/internal/logging"
	"area/server/internal/oidc"
	"area/server/internal/oidc/oidctest"
	"area/server/internal/runs"
	"area/server/internal/subscriptions"
	"area/server/internal/workflows"
)

// These tests check that a user never sees nor changes what belongs to
// another one (#38), from the HTTP request to the rows of PostgreSQL: the
// stores are those of the service, connected as area_api. Only the connectors
// are faked. Without a database, databasetest skips them; the comparison with
// the contract still runs.

// isolationChecks proves, for each operation of the contract that needs a
// session, that it stays within the account of that session.
// TestEveryOperationWithASessionIsChecked refuses an operation without one.
var isolationChecks = map[string]func(*scene, operation){
	"getMe":         checkGetMe,
	"deleteSession": checkDeleteSession,

	"authorizeIdentityLink": checkAuthorizeIdentityLink,
	"completeIdentityLink":  checkCompleteIdentityLink,

	"listWorkflows":          checkListWorkflows,
	"createWorkflow":         checkCreateWorkflow,
	"getWorkflow":            request{success: http.StatusOK}.checkHidden,
	"updateWorkflow":         request{body: `{"version": 1, ` + mvpBody[1:], success: http.StatusOK}.checkHidden,
	"deleteWorkflow":         request{success: http.StatusNoContent}.checkHidden,
	"activateWorkflow":       checkActivateWorkflow,
	"deactivateWorkflow":     request{active: true, success: http.StatusOK}.checkHidden,
	"setWorkflowPausePolicy": request{body: `{"pause_policy": "ignore"}`, success: http.StatusOK}.checkHidden,

	"listSubscriptions":     checkListSubscriptions,
	"authorizeSubscription": checkAuthorizeSubscription,
	"completeSubscription":  checkCompleteSubscription,

	"listRuns": checkListRuns,
	"getRun":   request{success: http.StatusOK}.checkHidden,
}

// The guard of the operations to come: one that is added to the contract, or
// implemented, fails here until its isolation is checked.
func TestEveryOperationWithASessionIsChecked(t *testing.T) {
	c := newClient(t)
	session := c.webSession()
	operations := operationsWithASession(t)
	// notImplementedYet (conformance_test.go) also lists operations without a
	// session, which have no isolation to check.
	waivedHere := 0
	for _, op := range operations {
		_, checked := isolationChecks[op.id]
		_, waived := notImplementedYet[op.id]
		if waived {
			waivedHere++
		}
		if checked == waived {
			t.Errorf("%s: want it either in isolationChecks, or in notImplementedYet while it answers 500", op.id)
			continue
		}
		if checked {
			continue
		}
		if got := c.do(op.method, op.at(uuid.New(), uuid.New()), "", session...); got.Code != http.StatusInternalServerError {
			t.Errorf("%s answers %d: it is implemented, move it from notImplementedYet to isolationChecks", op.id, got.Code)
		}
	}
	if listed := len(isolationChecks) + waivedHere; listed != len(operations) {
		t.Errorf("%d operations listed, want the %d of the contract that need a session", listed, len(operations))
	}
}

func TestAUserNeverReachesWhatBelongsToAnother(t *testing.T) {
	newScene := isolationScenes(t)
	for _, op := range operationsWithASession(t) {
		if check, ok := isolationChecks[op.id]; ok {
			t.Run(op.id, func(t *testing.T) { check(newScene(t), op) })
		}
	}
}

// request is a request on a workflow or a run, named by its id in the path.
type request struct {
	active  bool // the workflow is active when the request comes
	body    string
	success int // the status of the answer to the owner
}

// checkHidden checks that bob gets, for what belongs to alice, the answer of
// an id that does not exist, and changes nothing. alice then sends the same
// request, which succeeds: the refusal came from the session of bob, not from
// the request.
func (r request) checkHidden(s *scene, op operation) {
	s.t.Helper()
	workflowID, runID := s.addWorkflow(s.alice, r.active)
	before := s.view(s.alice)

	unknown := s.do(op.method, op.at(uuid.New(), uuid.New()), r.body, s.bob.session...)
	refused := s.do(op.method, op.at(workflowID, runID), r.body, s.bob.session...)

	wantAPIError(s.t, refused, http.StatusNotFound, "not_found")
	if refused.Code != unknown.Code || refused.Body.String() != unknown.Body.String() {
		s.t.Fatalf("bob gets %d %s, and %d %s for an unknown id: want the same answer",
			refused.Code, refused.Body, unknown.Code, unknown.Body)
	}
	s.wantUnchanged(s.alice, before)
	if got := s.do(op.method, op.at(workflowID, runID), r.body, s.alice.session...); got.Code != r.success {
		s.t.Fatalf("alice gets %d %s, want %d", got.Code, got.Body, r.success)
	}
}

func checkGetMe(s *scene, _ operation) {
	if alice, bob := s.userID(s.alice.session), s.userID(s.bob.session); alice != s.alice.id || bob != s.bob.id {
		s.t.Fatalf("me = %v for alice and %v for bob, want %v and %v", alice, bob, s.alice.id, s.bob.id)
	}
}

func checkDeleteSession(s *scene, op operation) {
	before := s.view(s.alice)

	if got := s.do(op.method, "/api"+op.path, "", s.bob.session...); got.Code != http.StatusNoContent {
		s.t.Fatalf("logout of bob: got %d %s, want 204", got.Code, got.Body)
	}

	wantAPIError(s.t, s.do(http.MethodGet, "/api/me", "", s.bob.session...), http.StatusUnauthorized, "unauthenticated")
	s.wantUnchanged(s.alice, before)
}

// bob opens a link with his own password only, and the one alice has opened
// still ends.
func checkAuthorizeIdentityLink(s *scene, op operation) {
	state := s.authorizeLink(s.alice)
	s.authorizeLink(s.bob)
	s.setPassword(s.alice, "the password of alice")

	refused := s.do(op.method, "/api"+op.path, linkBody("web", "the password of alice"), s.bob.session...)

	wantAPIError(s.t, refused, http.StatusUnauthorized, "invalid_credentials")
	if got := s.completeLink(s.alice, state); got.Code != http.StatusNoContent {
		s.t.Fatalf("end of the link of alice: got %d %s, want 204", got.Code, got.Body)
	}
}

// The state of alice is of no use to bob: her identity never logs into his
// account, nor his into hers (ADR 0034).
func checkCompleteIdentityLink(s *scene, _ operation) {
	state := s.authorizeLink(s.alice)
	alice, bob := s.view(s.alice), s.view(s.bob)

	wantAPIError(s.t, s.completeLink(s.bob, state), http.StatusBadRequest, "invalid_oauth_state")

	s.wantUnchanged(s.alice, alice)
	s.wantUnchanged(s.bob, bob)
	if got := s.completeLink(s.alice, state); got.Code != http.StatusNoContent {
		s.t.Fatalf("end of the link of alice, after the try of bob: got %d %s, want 204", got.Code, got.Body)
	}
	s.wantUnchanged(s.bob, bob)
}

func checkListWorkflows(s *scene, _ operation) {
	ofAlice, _ := s.addWorkflow(s.alice, false)
	ofBob, _ := s.addWorkflow(s.bob, false)

	if alice, bob := s.workflowIDs(s.alice), s.workflowIDs(s.bob); !slices.Equal(alice, []uuid.UUID{ofAlice}) || !slices.Equal(bob, []uuid.UUID{ofBob}) {
		s.t.Fatalf("workflows = %v for alice and %v for bob, want %v and %v", alice, bob, ofAlice, ofBob)
	}
}

func checkCreateWorkflow(s *scene, op operation) {
	before := s.view(s.alice)

	created := wantWorkflow(s.t, s.do(op.method, "/api"+op.path, mvpBody, s.bob.session...), http.StatusCreated)

	if got := s.workflowIDs(s.bob); len(got) != 1 || got[0].String() != created.ID {
		s.t.Fatalf("workflows of bob = %v, want the one just created, %s", got, created.ID)
	}
	s.wantUnchanged(s.alice, before)
}

// The services that alice has linked do not count for the workflows of bob.
func checkActivateWorkflow(s *scene, op operation) {
	request{success: http.StatusOK}.checkHidden(s, op)
	ofBob, _ := s.addWorkflow(s.bob, false)

	codes := validationCodes(s.t, s.do(op.method, op.at(ofBob, uuid.Nil), "", s.bob.session...))

	if !slices.Equal(codes, mvpServicesNotLinked) {
		s.t.Fatalf("activation by bob, who linked no service: errors = %v, want %v", codes, mvpServicesNotLinked)
	}
}

func checkListSubscriptions(s *scene, op operation) {
	s.addSubscription(s.bob, "mail")

	got := s.do(op.method, "/api"+op.path, "", s.bob.session...)

	if want := `[{"service":"mail","state":"active"}]`; got.Code != http.StatusOK || strings.TrimSpace(got.Body.String()) != want {
		s.t.Fatalf("subscriptions of bob: got %d %s, want 200 %s", got.Code, got.Body, want)
	}
}

// bob links the same service as alice at the same time: the flow of alice
// still ends.
func checkAuthorizeSubscription(s *scene, _ operation) {
	state := s.authorize(s.alice)
	s.authorize(s.bob)

	if got := s.complete(s.alice, state); got.Code != http.StatusOK {
		s.t.Fatalf("end of the flow of alice: got %d %s, want 200", got.Code, got.Body)
	}
}

// The state of alice is of no use to bob: the account of one at the service
// never ends up linked to the other (ADR 0016).
func checkCompleteSubscription(s *scene, _ operation) {
	state := s.authorize(s.alice)
	linked := s.linker.linked

	wantAPIError(s.t, s.complete(s.bob, state), http.StatusBadRequest, "invalid_oauth_state")

	if s.linker.linked != linked {
		s.t.Fatal("the code was exchanged for bob")
	}
	if got := s.complete(s.alice, state); got.Code != http.StatusOK {
		s.t.Fatalf("end of the flow of alice, after the try of bob: got %d %s, want 200", got.Code, got.Body)
	}
}

// Neither the id of a workflow of alice nor a cursor of its history opens it
// to bob.
func checkListRuns(s *scene, _ operation) {
	_, ofBob := s.addWorkflow(s.bob, false)
	workflowID, _ := s.addWorkflow(s.alice, false)
	s.addRun(workflowID)
	first := s.runs(s.alice, "?limit=1")
	if len(first.Items) != 1 || first.NextCursor == nil {
		s.t.Fatalf("first page of alice = %+v, want one of the 2 runs and a next cursor", first)
	}

	for query, want := range map[string][]uuid.UUID{
		"":                                    {ofBob},
		"?workflow_id=" + workflowID.String(): {},
		"?cursor=" + *first.NextCursor:        {ofBob},
		"?status=failed&limit=100":            {ofBob},
	} {
		got := []uuid.UUID{}
		for _, run := range s.runs(s.bob, query).Items {
			got = append(got, run.ID)
		}
		if !slices.Equal(got, want) {
			s.t.Errorf("GET /runs%s of bob = %v, want %v", query, got, want)
		}
	}
}

// operation is an operation of the contract.
type operation struct{ id, method, path string }

// at is the path of the operation on a workflow or a run, and on the service
// chat.
func (op operation) at(workflowID, runID uuid.UUID) string {
	return "/api" + strings.NewReplacer("{workflow_id}", workflowID.String(), "{run_id}", runID.String(), "{service}", "chat").Replace(op.path)
}

// operationsWithASession returns the operations that the contract does not
// declare with `security: []`, by id.
func operationsWithASession(t *testing.T) []operation {
	t.Helper()
	contract, err := openapi3.NewLoader().LoadFromFile("../../../contracts/openapi.yaml")
	if err != nil {
		t.Fatalf("load the contract: %v", err)
	}
	var operations []operation
	for path, item := range contract.Paths.Map() {
		for method, op := range item.Operations() {
			if op.Security == nil || len(*op.Security) > 0 {
				operations = append(operations, operation{op.OperationID, method, path})
			}
		}
	}
	slices.SortFunc(operations, func(a, b operation) int { return cmp.Compare(a.id, b.id) })
	return operations
}

// person is a user with an open session.
type person struct {
	id      uuid.UUID
	session []string // the headers of the requests
}

// scene is a router on the database, with two users of its own: alice, on
// the web, has linked chat and notes, the services of mvpBody; bob, on the
// mobile, has linked nothing.
type scene struct {
	*client
	ctx        context.Context
	migrator   *pgx.Conn // writes what the other services would
	linker     *fakeLinker
	provider   *oidctest.Provider
	alice, bob person
}

// isolationScenes migrates a fresh schema of the test database, and returns
// what opens a scene on it.
func isolationScenes(t *testing.T) func(*testing.T) *scene {
	t.Helper()
	ctx, conn, migrator := databasetest.Open(t)
	discard := slog.New(slog.DiscardHandler)
	linker := &fakeLinker{}
	accounts := auth.NewService(auth.NewPostgresStore(conn), mailbox, authtest.Inline{}, discard)
	provider := oidctest.NewProvider()
	server := api.NewServer(accounts,
		subscriptions.NewService(subscriptions.NewPostgresStore(conn), linker, publicURL, webOrigin),
		workflows.NewService(workflows.NewPostgresStore(conn), &fakeCatalogue{}, discard),
		runs.NewService(runs.NewPostgresStore(conn)),
		&fakeAbout{}, &fakeHealth{healthy: true},
		oidc.NewService(oidc.NewPostgresStore(conn), provider, accounts, webOrigin), webOrigin, nil, discard)
	router := api.NewRouter(logging.New(io.Discard, slog.LevelInfo), server)

	opened := 0
	return func(t *testing.T) *scene {
		t.Helper()
		opened++
		// Its own address: a single one could not register every scene.
		user := &client{t: t, router: router, address: address(opened)}
		s := &scene{client: user, ctx: ctx, migrator: migrator, linker: linker, provider: provider}
		alice, bob := fmt.Sprintf("alice-%d@example.com", opened), fmt.Sprintf("bob-%d@example.com", opened)
		s.register(alice, password)
		s.register(bob, password)
		s.alice = s.person(alice, []string{"Cookie", cookieHeader(s.webLogin(alice, password)), "Origin", webOrigin})
		s.bob = s.person(bob, bearer(s.mobileLogin(bob, password)))
		s.addSubscription(s.alice, "chat")
		s.addSubscription(s.alice, "notes")
		return s
	}
}

// person returns the user of address, whose id is read in the database: GET
// /me is one of the operations checked.
func (s *scene) person(address string, session []string) person {
	s.t.Helper()
	p := person{session: session}
	if err := s.migrator.QueryRow(s.ctx, `SELECT id FROM user_account WHERE email = $1`, address).Scan(&p.id); err != nil {
		s.t.Fatalf("read the account of %s: %v", address, err)
	}
	return p
}

// view is all that a user reads of their account.
func (s *scene) view(p person) string {
	s.t.Helper()
	var view strings.Builder
	for _, path := range []string{"/api/me", "/api/workflows", "/api/runs", "/api/subscriptions"} {
		got := s.do(http.MethodGet, path, "", p.session...)
		if got.Code != http.StatusOK {
			s.t.Fatalf("GET %s: got %d %s, want 200", path, got.Code, got.Body)
		}
		view.Write(got.Body.Bytes())
	}
	return view.String()
}

func (s *scene) wantUnchanged(p person, before string) {
	s.t.Helper()
	if after := s.view(p); after != before {
		s.t.Fatalf("the account changed from\n%s\nto\n%s", before, after)
	}
}

// addWorkflow creates the workflow of mvpBody for p, with a failed run, and
// returns both ids.
func (s *scene) addWorkflow(p person, active bool) (workflowID, runID uuid.UUID) {
	s.t.Helper()
	created := wantWorkflow(s.t, s.do(http.MethodPost, "/api/workflows", mvpBody, p.session...), http.StatusCreated)
	if active {
		wantWorkflow(s.t, s.do(http.MethodPost, "/api/workflows/"+created.ID+"/activate", "", p.session...), http.StatusOK)
	}
	workflowID = uuid.MustParse(created.ID)
	return workflowID, s.addRun(workflowID)
}

func (s *scene) addRun(workflowID uuid.UUID) uuid.UUID {
	s.t.Helper()
	var id uuid.UUID
	err := s.migrator.QueryRow(s.ctx, `INSERT INTO run (workflow_id, status, trigger_type, occurred_at, finished_at)
		VALUES ($1, 'failed', 'chat.mentioned', now(), now()) RETURNING id`, workflowID).Scan(&id)
	if err != nil {
		s.t.Fatalf("add a run: %v", err)
	}
	return id
}

func (s *scene) addSubscription(p person, service string) {
	s.t.Helper()
	_, err := s.migrator.Exec(s.ctx, `INSERT INTO subscription (user_id, service, state) VALUES ($1, $2, 'active')`, p.id, service)
	if err != nil {
		s.t.Fatalf("add a subscription: %v", err)
	}
}

func (s *scene) workflowIDs(p person) []uuid.UUID {
	s.t.Helper()
	got := s.do(http.MethodGet, "/api/workflows", "", p.session...)
	var list []struct {
		ID uuid.UUID `json:"id"`
	}
	if got.Code != http.StatusOK || json.Unmarshal(got.Body.Bytes(), &list) != nil {
		s.t.Fatalf("list the workflows: got %d %s, want 200", got.Code, got.Body)
	}
	ids := make([]uuid.UUID, 0, len(list))
	for _, w := range list {
		ids = append(ids, w.ID)
	}
	return ids
}

func (s *scene) runs(p person, query string) runPage {
	s.t.Helper()
	return wantRunPage(s.t, s.do(http.MethodGet, "/api/runs"+query, "", p.session...))
}

// authorizeLink opens the link of an identity to p, and returns its state. The
// provider then answers for the identity of p, with the code the-code.
func (s *scene) authorizeLink(p person) string {
	s.t.Helper()
	got := s.do(http.MethodPost, authorizeLinkPath, linkBody("web", password), p.session...)
	if got.Code != http.StatusOK {
		s.t.Fatalf("authorize the link: got %d %s, want 200", got.Code, got.Body)
	}
	return s.provider.Accept("code-of-"+p.id.String(), oidc.Claims{Subject: p.id.String(), Email: "id@example.com"})
}

func (s *scene) completeLink(p person, state string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.do(http.MethodPost, completeLinkPath, `{"state":"`+state+`","code":"code-of-`+p.id.String()+`"}`, p.session...)
}

// setPassword replaces the password of p, whose session stays open.
func (s *scene) setPassword(p person, password string) {
	s.t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.migrator.Exec(s.ctx, `UPDATE user_account SET password_hash = $2 WHERE id = $1`, p.id, hash); err != nil {
		s.t.Fatalf("change the password: %v", err)
	}
}

// authorize opens the link flow of p to chat, and returns its state.
func (s *scene) authorize(p person) string {
	s.t.Helper()
	got := s.do(http.MethodPost, "/api/subscriptions/chat/authorize", `{"client":"web"}`, p.session...)
	if got.Code != http.StatusOK {
		s.t.Fatalf("authorize: got %d %s, want 200", got.Code, got.Body)
	}
	return s.linker.state
}

func (s *scene) complete(p person, state string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.do(http.MethodPost, "/api/subscriptions/chat/complete", `{"state":"`+state+`","code":"the-code"}`, p.session...)
}
