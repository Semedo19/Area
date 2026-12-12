package workflows_test

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"area/server/internal/connectorsclient"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/workflows"
	"area/server/internal/workflows/workflowstest"
)

var (
	alice = uuid.MustParse("00000000-0000-0000-0000-00000000a11c")
	bob   = uuid.MustParse("00000000-0000-0000-0000-000000000b0b")
)

// fakeCatalogue stands in for the connectors. Its zero value finds no
// problem, and lists the service of each node, from its type.
type fakeCatalogue struct {
	problems []connectorsapi.WorkflowProblem
	err      error
	requests []connectorsapi.WorkflowValidationRequest
}

func (f *fakeCatalogue) ValidateWorkflow(_ context.Context, request connectorsapi.WorkflowValidationRequest) (connectorsapi.WorkflowValidation, error) {
	f.requests = append(f.requests, request)
	if f.err != nil {
		return connectorsapi.WorkflowValidation{}, f.err
	}
	subscriptions := []connectorsapi.NodeSubscription{serviceOf("trigger", request.Trigger.Type)}
	reactions := request.Reactions
	if c := request.Condition; c != nil {
		reactions = slices.Concat(reactions, c.ThenReactions, c.ElseReactions)
	}
	for _, r := range reactions {
		subscriptions = append(subscriptions, serviceOf(r.Id, r.Type))
	}
	return connectorsapi.WorkflowValidation{Problems: f.problems, NodeSubscriptions: subscriptions}, nil
}

func serviceOf(nodeID, typeID string) connectorsapi.NodeSubscription {
	service, _, _ := strings.Cut(typeID, ".")
	return connectorsapi.NodeSubscription{Node: nodeID, Service: service}
}

func newService() (*workflows.Service, *workflowstest.Store, *fakeCatalogue) {
	store := workflowstest.NewStore()
	catalogue := &fakeCatalogue{}
	return workflows.NewService(store, catalogue, slog.New(slog.DiscardHandler)), store, catalogue
}

// problems returns the problems of a *workflows.ValidationError.
func problems(t *testing.T, err error) []workflows.Problem {
	t.Helper()
	var invalid *workflows.ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("got %v, want a *workflows.ValidationError", err)
	}
	return invalid.Problems
}

func wantCodes(t *testing.T, err error, want ...string) {
	t.Helper()
	var got []string
	for _, p := range problems(t, err) {
		got = append(got, p.Code+"@"+p.Path)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("problems = %v, want %v", got, want)
	}
}

func TestCreateRecordsACanonicalWorkflow(t *testing.T) {
	service, _, catalogue := newService()
	def := mvp()
	def.Trigger.Params = map[string]any{"channel": "general", "since": "", "labels": []any{}, "limit": nil, "zero": float64(0), "off": false}

	created, err := service.Create(t.Context(), alice, def)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// The empty parameters are removed; 0 and false are values.
	want := map[string]any{"channel": "general", "zero": float64(0), "off": false}
	if !reflect.DeepEqual(created.Trigger.Params, want) || created.Active || created.NextNodeSeq != 5 {
		t.Fatalf("Create() = %+v, want canonical params %v, inactive, next node 5", created, want)
	}
	if len(catalogue.requests) != 1 || len(catalogue.requests[0].AcceptedDeprecatedTypes) != 0 {
		t.Fatalf("requests to the connectors = %+v, want one, accepting no deprecated type", catalogue.requests)
	}
}

func TestCreateChecksTheStructure(t *testing.T) {
	right := "x"
	tests := []struct {
		name string
		edit func(*workflows.Definition)
		want []string
	}{
		{"a name of 100 characters", func(d *workflows.Definition) { d.Name = strings.Repeat("é", 100) }, nil},
		{"an empty name", func(d *workflows.Definition) { d.Name = "" }, []string{"name_empty@name"}},
		{"a name of 101 characters", func(d *workflows.Definition) { d.Name = strings.Repeat("é", 101) }, []string{"name_too_long@name"}},
		{"no reaction", func(d *workflows.Definition) { d.Reactions = nil }, []string{"no_reaction@reactions"}},
		{"a filter: one empty branch", func(d *workflows.Definition) {
			d.Condition = &workflows.Condition{ID: "node_2", Left: "{{ trigger.text }}", Operator: "equals", Right: &right,
				Then: []workflows.Reaction{{ID: "node_3", Type: "chat.post"}}}
		}, nil},
		{"two empty branches", func(d *workflows.Definition) {
			d.Condition = &workflows.Condition{ID: "node_2", Left: "{{ trigger.text }}", Operator: "equals", Right: &right}
		}, []string{"both_branches_empty@node_2"}},
		{"ids that are not node_N", func(d *workflows.Definition) {
			for _, id := range []string{"node_0", "node_01", "trigger", "step", "", "node_2147483647"} {
				d.Reactions = append(d.Reactions, workflows.Reaction{ID: id, Type: "chat.post"})
			}
		}, []string{"invalid_node_id@node_0.id", "invalid_node_id@node_01.id", "invalid_node_id@trigger.id",
			"invalid_node_id@step.id", "invalid_node_id@.id", "invalid_node_id@node_2147483647.id"}},
		{"an id used twice", func(d *workflows.Definition) {
			d.Condition = &workflows.Condition{ID: "node_1", Left: "{{ trigger.text }}", Operator: "is_empty",
				Else: []workflows.Reaction{{ID: "node_1", Type: "chat.post"}}}
		}, []string{"duplicate_node_id@node_1.id", "duplicate_node_id@node_1.id"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, store, _ := newService()
			def := area("structure")
			tt.edit(&def)

			_, err := service.Create(t.Context(), alice, def)

			if tt.want == nil {
				if err != nil {
					t.Fatalf("Create() = %v, want it recorded", err)
				}
				return
			}
			wantCodes(t, err, tt.want...)
			if list, _ := store.List(t.Context(), alice); len(list) != 0 {
				t.Fatalf("%d workflows recorded, want none", len(list))
			}
		})
	}
}

// Every problem comes at once: those of the structure, then those of the
// connectors, which are asked even when the structure is wrong (ADR 0023).
func TestCreateReturnsEveryProblemAtOnce(t *testing.T) {
	service, _, catalogue := newService()
	catalogue.problems = []connectorsapi.WorkflowProblem{
		{Code: connectorsapi.WorkflowProblemCodeUnknownParam, Path: "node_1.params.colour"},
	}
	def := area("")

	_, err := service.Create(t.Context(), alice, def)

	wantCodes(t, err, "name_empty@name", "unknown_param@node_1.params.colour")
}

func TestCreateNeedsTheConnectors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error
	}{
		{"unreachable", connectorsclient.ErrUnreachable, workflows.ErrCatalogueUnavailable},
		{"refused", connectorsclient.ErrRefused, workflows.ErrCatalogueUnavailable},
		{"too large to send", connectorsclient.ErrTooLarge, workflows.ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, _, catalogue := newService()
			catalogue.err = tt.err

			_, err := service.Create(t.Context(), alice, area("x"))

			if !errors.Is(err, tt.want) {
				t.Fatalf("Create() = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestUpdateNumbersNewNodesAfterTheStoredOnes(t *testing.T) {
	service, _, catalogue := newService()
	created, _ := service.Create(t.Context(), alice, mvp()) // node_1 to node_4: next node 5

	reused := area("v2")
	reused.Reactions = append(reused.Reactions, workflows.Reaction{ID: "node_2", Type: "chat.post"}, workflows.Reaction{ID: "node_7", Type: "chat.post"})
	reused.Reactions[0].ID = "node_4" // a node kept from the stored version
	_, err := service.Update(t.Context(), alice, created.ID, 1, withoutNode(reused, "node_2"))
	if err != nil {
		t.Fatalf("Update with kept and new nodes: %v", err)
	}
	updated, _ := service.Get(t.Context(), alice, created.ID)
	if updated.Version != 2 || updated.NextNodeSeq != 8 {
		t.Fatalf("Update() = version %d, next node %d, want 2 and 8", updated.Version, updated.NextNodeSeq)
	}
	// The types of the stored version stay accepted if deprecated (ADR 0012).
	accepted := catalogue.requests[len(catalogue.requests)-1].AcceptedDeprecatedTypes
	if !slices.Equal(accepted, []string{"chat.mentioned", "chat.react", "chat.post", "notes.write"}) {
		t.Fatalf("accepted deprecated types = %v, want those of the stored version", accepted)
	}

	// node_2 was deleted by the last update: it is never given again.
	_, err = service.Update(t.Context(), alice, created.ID, 2, reused)
	wantCodes(t, err, "node_id_reused@node_2.id")
	if args := problems(t, err)[0].Args; args["next_node_seq"] != "8" {
		t.Fatalf("args = %v, want next_node_seq 8", args)
	}
}

func TestUpdateRefusesAWorkflowThatMayRun(t *testing.T) {
	service, store, catalogue := newService()
	store.SetSubscription(alice, "chat", "active")
	active, _ := service.Create(t.Context(), alice, area("active"))
	if _, err := service.Activate(t.Context(), alice, active.ID); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	running, _ := service.Create(t.Context(), alice, area("running"))
	store.SetRunning(running.ID, true)
	asked := len(catalogue.requests)

	tests := []struct {
		name    string
		user    uuid.UUID
		id      uuid.UUID
		version int
		want    error
	}{
		{"active", alice, active.ID, 1, workflows.ErrActive},
		{"read at another version", alice, running.ID, 2, workflows.ErrModified},
		{"with a running run", alice, running.ID, 1, workflows.ErrRunning},
		{"of another user", bob, running.ID, 1, workflows.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := service.Update(t.Context(), tt.user, tt.id, tt.version, area("x")); !errors.Is(err, tt.want) {
				t.Fatalf("Update() = %v, want %v", err, tt.want)
			}
		})
	}
	// Only the running runs needed the new definition to be checked.
	if got := len(catalogue.requests) - asked; got != 1 {
		t.Fatalf("%d checks by the connectors, want 1", got)
	}
}

func TestActivateChecksTheLinkedServices(t *testing.T) {
	service, store, catalogue := newService()
	created, _ := service.Create(t.Context(), alice, mvp())
	store.SetSubscription(alice, "chat", "needs_reconnect")

	_, err := service.Activate(t.Context(), alice, created.ID)

	// A Subscription to reconnect counts as linked; notes is not linked.
	wantCodes(t, err, "service_not_linked@node_3.type")
	if args := problems(t, err)[0].Args; args["service"] != "notes" {
		t.Fatalf("args = %v, want the service notes", args)
	}
	// Every type of the workflow stays accepted if deprecated (ADR 0012).
	accepted := catalogue.requests[len(catalogue.requests)-1].AcceptedDeprecatedTypes
	if len(accepted) != 4 {
		t.Fatalf("accepted deprecated types = %v, want the 4 types of the workflow", accepted)
	}

	store.SetSubscription(alice, "notes", "active")
	activated, err := service.Activate(t.Context(), alice, created.ID)
	if err != nil || !activated.Active || !activated.Paused {
		t.Fatalf("Activate() = %+v, %v, want it active and paused until chat is reconnected", activated, err)
	}
}

func TestActivateChecksAgainstTheCatalogueOfTheMoment(t *testing.T) {
	service, store, catalogue := newService()
	created, _ := service.Create(t.Context(), alice, area("gone"))
	store.SetSubscription(alice, "chat", "active")
	catalogue.problems = []connectorsapi.WorkflowProblem{{Code: connectorsapi.WorkflowProblemCodeUnknownNodeType, Path: "node_1.type"}}

	_, err := service.Activate(t.Context(), alice, created.ID)

	wantCodes(t, err, "unknown_node_type@node_1.type")
	if got, _ := service.Get(t.Context(), alice, created.ID); got.Active {
		t.Fatal("activated despite the problem")
	}
}

func TestActivateLeavesAnActiveWorkflowAsItIs(t *testing.T) {
	service, store, catalogue := newService()
	created, _ := service.Create(t.Context(), alice, area("twice"))
	store.SetSubscription(alice, "chat", "active")
	if _, err := service.Activate(t.Context(), alice, created.ID); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	asked := len(catalogue.requests)

	again, err := service.Activate(t.Context(), alice, created.ID)

	if err != nil || !again.Active || len(catalogue.requests) != asked {
		t.Fatalf("second Activate() = %+v, %v after %d checks, want it as it is, unchecked", again, err, len(catalogue.requests)-asked)
	}
}

// withoutNode returns def without the reaction id of its main chain.
func withoutNode(def workflows.Definition, id string) workflows.Definition {
	out := def
	out.Reactions = slices.DeleteFunc(slices.Clone(def.Reactions), func(r workflows.Reaction) bool { return r.ID == id })
	return out
}

// changingStore is a store whose workflow changes between the check of an
// activation and the activation itself, changes times.
type changingStore struct {
	*workflowstest.Store
	changes int
}

func (s *changingStore) Activate(ctx context.Context, userID, id uuid.UUID, version int) (workflows.Workflow, error) {
	if s.changes > 0 {
		s.changes--
		return workflows.Workflow{}, workflows.ErrModified
	}
	return s.Store.Activate(ctx, userID, id, version)
}

// A workflow changed while being checked is checked again: the definition
// activated is always one that was checked.
func TestActivateChecksAgainAWorkflowThatChanged(t *testing.T) {
	for _, tt := range []struct {
		changes, checks int
		activated       bool
	}{{1, 2, true}, {3, 3, false}} {
		store := &changingStore{Store: workflowstest.NewStore(), changes: tt.changes}
		catalogue := &fakeCatalogue{}
		service := workflows.NewService(store, catalogue, slog.New(slog.DiscardHandler))
		store.SetSubscription(alice, "chat", "active")
		created, _ := service.Create(t.Context(), alice, area("moving"))
		catalogue.requests = nil

		got, err := service.Activate(t.Context(), alice, created.ID)

		if (err == nil) != tt.activated || got.Active != tt.activated || len(catalogue.requests) != tt.checks {
			t.Fatalf("%d changes: Activate() = %+v, %v after %d checks, want activated %v after %d",
				tt.changes, got, err, len(catalogue.requests), tt.activated, tt.checks)
		}
	}
}

// PostgreSQL stores no NUL character, in a text or in a jsonb: a workflow
// that holds one is refused before anything else, instead of failing on
// write.
func TestCreateRefusesTheNULCharacter(t *testing.T) {
	nul := "a\x00b"
	tests := []struct {
		name string
		edit func(*workflows.Definition)
	}{
		{"in the name", func(d *workflows.Definition) { d.Name = nul }},
		{"in a parameter", func(d *workflows.Definition) { d.Reactions[0].Params = map[string]any{"text": nul} }},
		{"in the key of a parameter", func(d *workflows.Definition) { d.Trigger.Params = map[string]any{nul: "x"} }},
		{"in an item of a list", func(d *workflows.Definition) { d.Reactions[0].Params = map[string]any{"tags": []any{"ok", nul}} }},
		{"in the operand of the condition", func(d *workflows.Definition) {
			d.Condition = &workflows.Condition{ID: "node_2", Left: "{{ trigger.tags }}", Operator: "contains", Right: &nul,
				Then: []workflows.Reaction{{ID: "node_3", Type: "chat.post"}}}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, store, catalogue := newService()
			def := area("nul")
			tt.edit(&def)

			_, err := service.Create(t.Context(), alice, def)

			if !errors.Is(err, workflows.ErrNULText) || len(catalogue.requests) != 0 {
				t.Fatalf("Create() = %v after %d checks, want ErrNULText before any check", err, len(catalogue.requests))
			}
			if list, _ := store.List(t.Context(), alice); len(list) != 0 {
				t.Fatalf("%d workflows recorded, want none", len(list))
			}
		})
	}
}
