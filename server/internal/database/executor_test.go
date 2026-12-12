package database

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	areanode "area/server/internal/node"
	"area/server/internal/worker"
)

// These tests run the run executor (#48) as area_worker, on runs written by
// the migrator, with fake REActions. They check that each run and each step
// is recorded as ADR 0013 says (docs/architecture/failure-semantics.md).

func text(s string) areanode.Text { return areanode.Text{"en": s, "fr": s} }

// fakeNode declares a node type for the registry; the executor never calls
// it: the REActions go through the Reactor.
type fakeNode struct{ spec areanode.Spec }

func (f fakeNode) Spec() areanode.Spec                          { return f.spec }
func (fakeNode) Validate(areanode.Values) []areanode.ParamError { return nil }
func (fakeNode) Poll(context.Context, areanode.PollInput) ([]areanode.Occurrence, error) {
	return nil, nil
}

func (fakeNode) Execute(context.Context, areanode.ExecInput) (areanode.Values, error) {
	return nil, nil
}

// executorRegistry declares the node types of the test workflows.
func executorRegistry(t *testing.T) *areanode.Registry {
	t.Helper()
	param := func(id string) areanode.Param {
		return areanode.Param{ID: id, Type: areanode.TypeString, Required: true, Name: text(id), Description: text(id)}
	}
	output := func(id string, typ areanode.Type) areanode.Output {
		return areanode.Output{ID: id, Type: typ, Name: text(id)}
	}
	reg, err := areanode.NewRegistry(
		areanode.Service{
			Spec: areanode.ServiceSpec{ID: "github", Name: text("GitHub"), Description: text("GitHub"), Subscription: areanode.SubscriptionOAuth2},
			Actions: []areanode.Action{fakeNode{areanode.Spec{
				ID: "github.issue_opened", Name: text("New issue"), Description: text("New issue"),
				Params: []areanode.Param{param("repo")},
				Outputs: []areanode.Output{
					output("title", areanode.TypeString), output("labels", areanode.TypeStringList),
					output("opened_at", areanode.TypeDatetime),
				},
			}}},
		},
		areanode.Service{
			Spec: areanode.ServiceSpec{ID: "discord", Name: text("Discord"), Description: text("Discord"), Subscription: areanode.SubscriptionOAuth2},
			Reactions: []areanode.Reaction{fakeNode{areanode.Spec{
				ID: "discord.send_message", Name: text("Send"), Description: text("Send"),
				Params:  []areanode.Param{param("channel"), param("text")},
				Outputs: []areanode.Output{output("message_url", areanode.TypeString)},
			}}},
		},
	)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return reg
}

// fakeReactor sends the messages, and fails the calls of a channel with the
// errors queued for it, one per call.
type fakeReactor struct {
	mu     sync.Mutex
	fail   map[string][]error // by channel
	calls  []worker.ReactionCall
	during func() // if set, called in each call, before it answers
}

func (f *fakeReactor) react(_ context.Context, call worker.ReactionCall) (areanode.Values, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
	if f.during != nil {
		f.during()
	}
	channel, _ := call.Params["channel"].(string)
	if errs := f.fail[channel]; len(errs) > 0 {
		f.fail[channel] = errs[1:]
		return nil, errs[0]
	}
	return areanode.Values{"message_url": "https://discord.test/" + channel}, nil
}

// channels lists the channel of each call, in order.
func (f *fakeReactor) channels() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []string{}
	for _, c := range f.calls {
		ch, _ := c.Params["channel"].(string)
		out = append(out, ch)
	}
	return out
}

type executorEnv struct {
	t        *testing.T
	ctx      context.Context
	migrator *pgx.Conn
	pool     *pgxpool.Pool
	reactor  *fakeReactor
	execute  worker.Executor
}

func newExecutorEnv(t *testing.T) *executorEnv {
	t.Helper()
	ctx, migratorConfig, migrator := migratedSchema(t)
	pool := rolePool(t, ctx, migrator, migratorConfig, envWorkerURL, "area_worker")
	reactor := &fakeReactor{fail: map[string][]error{}}
	execute := worker.NewExecutor(pool, executorRegistry(t), reactor.react, slog.New(slog.DiscardHandler))
	return &executorEnv{t: t, ctx: ctx, migrator: migrator, pool: pool, reactor: reactor, execute: execute}
}

func (e *executorEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.migrator.Exec(e.ctx, sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

// workflow creates the workflow of nodes: the condition holds when the issue
// has the label bug, and each reaction posts "<title> at <opened_at>" in the
// channel named after its node.
func (e *executorEnv) workflow(nodes []node) string {
	e.t.Helper()
	id, err := insertWorkflow(e.ctx, e.migrator, nodes)
	if err != nil {
		e.t.Fatal(err)
	}
	e.exec(`UPDATE workflow_node SET params = CASE kind
			WHEN 'trigger' THEN '{"repo": "team/area"}'
			WHEN 'condition' THEN '{"left": "{{ trigger.labels }}", "operator": "contains", "right": "bug"}'
			ELSE jsonb_build_object('channel', node_id, 'text', '{{ trigger.title }} at {{ trigger.opened_at }}')
		END WHERE workflow_id = $1`, id)
	return id
}

// run queues a run of the workflow for an issue with these labels.
func (e *executorEnv) run(workflow string, labels string) string {
	e.t.Helper()
	var id string
	err := e.migrator.QueryRow(e.ctx, `INSERT INTO run (workflow_id, status, trigger_type, trigger_outputs, occurred_at)
		VALUES ($1, 'queued', 'github.issue_opened',
			jsonb_build_object('title', 'Crash', 'labels', $2::jsonb, 'opened_at', '2026-12-11T10:00:00.5Z'), now())
		RETURNING id`, workflow, labels).Scan(&id)
	if err != nil {
		e.t.Fatalf("insert a run: %v", err)
	}
	return id
}

// try executes one try of the run.
func (e *executorEnv) try(runID string, last bool) error {
	e.t.Helper()
	return e.tryWith(e.ctx, runID, last)
}

// tryWith executes one try of the run with the context River would give.
func (e *executorEnv) tryWith(ctx context.Context, runID string, last bool) error {
	e.t.Helper()
	var job worker.Job
	if err := job.RunID.Scan(runID); err != nil {
		e.t.Fatal(err)
	}
	job.Last = last
	return e.execute(ctx, job)
}

// setParams replaces the params of a node of the workflow.
func (e *executorEnv) setParams(workflow, nodeID, params string) {
	e.t.Helper()
	e.exec("UPDATE workflow_node SET params = $3 WHERE workflow_id = $1 AND node_id = $2", workflow, nodeID, params)
}

// runState is what the run table says of a run.
func (e *executorEnv) runState(runID string) (status string, finished bool) {
	e.t.Helper()
	err := e.migrator.QueryRow(e.ctx, "SELECT status, finished_at IS NOT NULL FROM run WHERE id = $1", runID).
		Scan(&status, &finished)
	if err != nil {
		e.t.Fatalf("read run: %v", err)
	}
	return status, finished
}

// stepState is one step, as the tests compare it.
type stepState struct {
	Node     string
	Status   string
	Attempts int
	Branch   string // condition only
	Code     string // failed only
}

// steps returns the steps of the run in their order.
func (e *executorEnv) steps(runID string) []stepState {
	e.t.Helper()
	rows, err := e.migrator.Query(e.ctx, `SELECT node_id, status, attempts, coalesce(branch, ''), coalesce(error_code, '')
		FROM run_step WHERE run_id = $1 ORDER BY seq`, runID)
	if err != nil {
		e.t.Fatalf("read steps: %v", err)
	}
	defer rows.Close()
	out := []stepState{}
	for rows.Next() {
		var s stepState
		if err := rows.Scan(&s.Node, &s.Status, &s.Attempts, &s.Branch, &s.Code); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *executorEnv) wantRun(runID, status string, finished bool, steps []stepState) {
	e.t.Helper()
	if gotStatus, gotFinished := e.runState(runID); gotStatus != status || gotFinished != finished {
		e.t.Errorf("run is %s (finished %t), want %s (finished %t)", gotStatus, gotFinished, status, finished)
	}
	if got := e.steps(runID); !reflect.DeepEqual(got, steps) {
		e.t.Errorf("steps =\n%+v\nwant\n%+v", got, steps)
	}
}

func (e *executorEnv) wantCalls(channels ...string) {
	e.t.Helper()
	if channels == nil {
		channels = []string{}
	}
	if got := e.reactor.channels(); !reflect.DeepEqual(got, channels) {
		e.t.Errorf("reactions executed in %v, want %v", got, channels)
	}
}

func wantJobCancel(t *testing.T, err error) {
	t.Helper()
	var cancel *river.JobCancelError
	if !errors.As(err, &cancel) {
		t.Errorf("try returned %v, want river.JobCancel: the run is in the dead letter", err)
	}
}

func temporary() error {
	return areanode.Temporary(areanode.CodeServiceUnavailable, "Discord answered 503")
}

// wantRetry checks that a try ended for River to try again later: a
// retryable failure with this code, not river.JobCancel.
func wantRetry(t *testing.T, err error, code string) {
	t.Helper()
	var failure *areanode.Error
	var cancel *river.JobCancelError
	if errors.As(err, &cancel) || !errors.As(err, &failure) || !failure.Retryable || failure.Code != code {
		t.Errorf("try returned %v, want a retryable %s failure, for River to try again", err, code)
	}
}

// TestExecutorRecordsASucceededRun is the first criterion of #48: a run
// that succeeds, in either branch of the MVP workflow.
func TestExecutorRecordsASucceededRun(t *testing.T) {
	t.Run("then", func(t *testing.T) {
		e := newExecutorEnv(t)
		runID := e.run(e.workflow(mvpWorkflow()), `["bug", "ui"]`)

		if err := e.try(runID, false); err != nil {
			t.Fatalf("try: %v", err)
		}

		e.wantRun(runID, "succeeded", true, []stepState{
			{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
			{Node: "node_2", Status: "succeeded", Attempts: 1},
			{Node: "node_3", Status: "succeeded", Attempts: 1},
		})
		e.wantCalls("node_2", "node_3")
		call := e.reactor.calls[0]
		// The datetime went through JSON in the run: it is read back as a
		// date, and written in the format of ADR 0009.
		if call.Params["text"] != "Crash at 2026-12-11T10:00:00Z" || call.UserID.String() != ownerID ||
			call.RunID.String() != runID || call.NodeID != "node_2" || call.NodeType != "discord.send_message" {
			t.Errorf("reaction call = %+v", call)
		}
		var outputs map[string]any
		if err := e.migrator.QueryRow(e.ctx, "SELECT outputs FROM run_step WHERE run_id = $1 AND node_id = 'node_2'", runID).
			Scan(&outputs); err != nil || outputs["message_url"] != "https://discord.test/node_2" {
			t.Errorf("outputs of node_2 = %v (%v)", outputs, err)
		}
	})

	t.Run("else", func(t *testing.T) {
		e := newExecutorEnv(t)
		runID := e.run(e.workflow(mvpWorkflow()), `[]`)

		if err := e.try(runID, false); err != nil {
			t.Fatalf("try: %v", err)
		}

		e.wantRun(runID, "succeeded", true, []stepState{
			{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "else"},
			{Node: "node_4", Status: "succeeded", Attempts: 1},
		})
		e.wantCalls("node_4")
	})

	// A filter that sets an item aside ends in success, with no reaction
	// after the condition (ADR 0013, §4, point 5).
	t.Run("empty branch", func(t *testing.T) {
		e := newExecutorEnv(t)
		runID := e.run(e.workflow([]node{trigger(), condition("node_1", 1), reaction("node_2", "then", 0)}), `[]`)

		if err := e.try(runID, false); err != nil {
			t.Fatalf("try: %v", err)
		}

		e.wantRun(runID, "succeeded", true, []stepState{
			{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "else"},
		})
		e.wantCalls()
	})
}

// TestExecutorRecordsAFailedRun is the second criterion of #48: a run that
// fails goes to the dead letter, and the following nodes are skipped.
func TestExecutorRecordsAFailedRun(t *testing.T) {
	t.Run("permanent failure", func(t *testing.T) {
		e := newExecutorEnv(t)
		runID := e.run(e.workflow(mvpWorkflow()), `["bug"]`)
		e.reactor.fail["node_2"] = []error{areanode.Permanent(areanode.CodeForbidden, "Discord answered 403")}

		wantJobCancel(t, e.try(runID, false))

		e.wantRun(runID, "failed", true, []stepState{
			{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
			{Node: "node_2", Status: "failed", Attempts: 1, Code: "forbidden"},
			{Node: "node_3", Status: "skipped"},
		})
		e.wantCalls("node_2")
	})

	t.Run("temporary failure on the last try", func(t *testing.T) {
		e := newExecutorEnv(t)
		runID := e.run(e.workflow(mvpWorkflow()), `["bug"]`)
		e.reactor.fail["node_2"] = []error{temporary()}

		wantJobCancel(t, e.try(runID, true))

		e.wantRun(runID, "failed", true, []stepState{
			{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
			{Node: "node_2", Status: "failed", Attempts: 1, Code: "service_unavailable"},
			{Node: "node_3", Status: "skipped"},
		})
	})

	// Before the condition, no branch is taken: the condition is skipped,
	// and no reaction of either branch gets a step.
	t.Run("failure before the condition", func(t *testing.T) {
		e := newExecutorEnv(t)
		runID := e.run(e.workflow([]node{
			trigger(), reaction("node_1", "main", 1), condition("node_2", 2),
			reaction("node_3", "then", 0), reaction("node_4", "else", 0),
		}), `["bug"]`)
		e.reactor.fail["node_1"] = []error{areanode.Permanent(areanode.CodeNotFound, "no such channel")}

		wantJobCancel(t, e.try(runID, false))

		e.wantRun(runID, "failed", true, []stepState{
			{Node: "node_1", Status: "failed", Attempts: 1, Code: "not_found"},
			{Node: "node_2", Status: "skipped"},
		})
	})

	// A condition that reads a key its trigger no longer declares fails for
	// good; no branch is taken, so no reaction gets a step.
	t.Run("failed condition", func(t *testing.T) {
		e := newExecutorEnv(t)
		workflowID := e.workflow(mvpWorkflow())
		e.setParams(workflowID, "node_1", `{"left": "{{ trigger.milestone }}", "operator": "is_empty"}`)
		runID := e.run(workflowID, `["bug"]`)

		wantJobCancel(t, e.try(runID, false))

		e.wantRun(runID, "failed", true, []stepState{
			{Node: "node_1", Status: "failed", Attempts: 1, Code: "invalid_params"},
		})
		e.wantCalls()
	})
}

// A temporary failure with tries left keeps the run going: the next try
// resumes at the node that failed, and never does again what succeeded.
func TestExecutorResumesAtTheFirstNodeNotSucceeded(t *testing.T) {
	e := newExecutorEnv(t)
	runID := e.run(e.workflow(mvpWorkflow()), `["bug"]`)
	e.reactor.fail["node_3"] = []error{temporary()}

	err := e.try(runID, false)

	var failure *areanode.Error
	if !errors.As(err, &failure) || failure.Code != "service_unavailable" {
		t.Fatalf("try returned %v, want the temporary failure, for River to try again", err)
	}
	e.wantRun(runID, "retrying", false, []stepState{
		{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
		{Node: "node_2", Status: "succeeded", Attempts: 1},
		{Node: "node_3", Status: "failed", Attempts: 1, Code: "service_unavailable"},
	})

	if err := e.try(runID, false); err != nil {
		t.Fatalf("second try: %v", err)
	}

	e.wantRun(runID, "succeeded", true, []stepState{
		{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
		{Node: "node_2", Status: "succeeded", Attempts: 1},
		{Node: "node_3", Status: "succeeded", Attempts: 2},
	})
	e.wantCalls("node_2", "node_3", "node_3")
}

// A node that runs again reads what an earlier try recorded for the nodes
// before it: read back as Outdated, an unchanged value is still there.
func TestExecutorReadsTheKeysRecordedByAnEarlierTry(t *testing.T) {
	e := newExecutorEnv(t)
	workflowID := e.workflow(mvpWorkflow())
	e.setParams(workflowID, "node_3", `{"channel": "node_3", "text": "posted at {{ node_2.message_url }}"}`)
	runID := e.run(workflowID, `["bug"]`)
	e.reactor.fail["node_3"] = []error{temporary()}
	wantRetry(t, e.try(runID, false), "service_unavailable")

	if err := e.try(runID, false); err != nil {
		t.Fatalf("second try: %v", err)
	}

	last := e.reactor.calls[len(e.reactor.calls)-1]
	if last.NodeID != "node_3" || last.Params["text"] != "posted at https://discord.test/node_2" {
		t.Errorf("second call of node_3 = %+v, want the message_url recorded by the first try", last)
	}
}

// A try that River cuts (jobs.RunTimeout), or that a stopping worker
// cancels, still records its failure: otherwise the run would stay running
// with no step for its node.
func TestExecutorRecordsAFailureAfterTheTryIsCancelled(t *testing.T) {
	for _, last := range []bool{false, true} {
		e := newExecutorEnv(t)
		runID := e.run(e.workflow(mvpWorkflow()), `["bug"]`)
		ctx, cancel := context.WithCancel(e.ctx)
		e.reactor.during = cancel
		e.reactor.fail["node_2"] = []error{context.Canceled}

		err := e.tryWith(ctx, runID, last)

		if !last {
			wantRetry(t, err, "timeout")
			e.wantRun(runID, "retrying", false, []stepState{
				{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
				{Node: "node_2", Status: "failed", Attempts: 1, Code: "timeout"},
			})
			continue
		}
		wantJobCancel(t, err)
		e.wantRun(runID, "failed", true, []stepState{
			{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
			{Node: "node_2", Status: "failed", Attempts: 1, Code: "timeout"},
			{Node: "node_3", Status: "skipped"},
		})
	}
}

// A token refused for good puts the run on hold: the following nodes get no
// step, and will run once the service is linked again (ADR 0013, §6). Then
// the run resumes at the node whose token was refused.
func TestExecutorHoldsTheRunOnARejectedToken(t *testing.T) {
	e := newExecutorEnv(t)
	runID := e.run(e.workflow(mvpWorkflow()), `["bug"]`)
	e.reactor.fail["node_2"] = []error{areanode.Permanent(areanode.CodeTokenRejected, "token revoked")}

	if err := e.try(runID, false); err != nil {
		t.Fatalf("try: %v, want nil: the job ends, the scheduler queues another one", err)
	}

	e.wantRun(runID, "held", false, []stepState{
		{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
		{Node: "node_2", Status: "failed", Attempts: 1, Code: "token_rejected"},
	})

	// The service is linked again: the scheduler queues the run (ADR 0010).
	e.exec("UPDATE run SET status = 'queued' WHERE id = $1", runID)
	if err := e.try(runID, false); err != nil {
		t.Fatalf("resume: %v", err)
	}

	e.wantRun(runID, "succeeded", true, []stepState{
		{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
		{Node: "node_2", Status: "succeeded", Attempts: 2},
		{Node: "node_3", Status: "succeeded", Attempts: 1},
	})
	e.wantCalls("node_2", "node_2", "node_3")
}

// An error the connectors did not classify means they could not be reached:
// it is temporary, and its text, which may hold a URL, is not recorded.
func TestExecutorTreatsAnUnclassifiedErrorAsConnectorsUnavailable(t *testing.T) {
	e := newExecutorEnv(t)
	runID := e.run(e.workflow(mvpWorkflow()), `["bug"]`)
	e.reactor.fail["node_2"] = []error{errors.New("dial tcp connectors:8080?token=secret-canary")}

	wantRetry(t, e.try(runID, false), "connectors_unavailable")

	e.wantRun(runID, "retrying", false, []stepState{
		{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
		{Node: "node_2", Status: "failed", Attempts: 1, Code: "connectors_unavailable"},
	})
	var message string
	if err := e.migrator.QueryRow(e.ctx, "SELECT error_message FROM run_step WHERE run_id = $1 AND node_id = 'node_2'", runID).
		Scan(&message); err != nil || strings.Contains(message, "secret-canary") {
		t.Errorf("error message = %q (%v), want one that does not quote the error", message, err)
	}
}

// A run that no longer waits for the worker is never executed again.
func TestExecutorLeavesRunsThatAreNotWaiting(t *testing.T) {
	for _, status := range []string{"succeeded", "failed", "held", "ignored"} {
		t.Run(status, func(t *testing.T) {
			e := newExecutorEnv(t)
			runID := e.run(e.workflow(mvpWorkflow()), `["bug"]`)
			e.exec(`UPDATE run SET status = $2, finished_at = CASE WHEN $2 IN ('succeeded', 'failed', 'ignored') THEN now() END
				WHERE id = $1`, runID, status)

			if err := e.try(runID, false); err != nil {
				t.Fatalf("try: %v", err)
			}

			e.wantRun(runID, status, status != "held", []stepState{})
			e.wantCalls()
		})
	}
}

// A replay resumes at the node that failed, with the current definition,
// and never does again a reaction that succeeded (ADR 0013, §7).
func TestExecutorReplaysFromTheFailedNode(t *testing.T) {
	e := newExecutorEnv(t)
	runID := e.run(e.workflow(mvpWorkflow()), `["bug"]`)
	e.reactor.fail["node_3"] = []error{areanode.Permanent(areanode.CodeForbidden, "Discord answered 403")}
	wantJobCancel(t, e.try(runID, false))

	// The replay of the API (#135): the run is queued again.
	e.exec("UPDATE run SET status = 'queued', finished_at = NULL WHERE id = $1", runID)
	if err := e.try(runID, false); err != nil {
		t.Fatalf("replay: %v", err)
	}

	e.wantRun(runID, "succeeded", true, []stepState{
		{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
		{Node: "node_2", Status: "succeeded", Attempts: 1},
		{Node: "node_3", Status: "succeeded", Attempts: 2},
	})
	e.wantCalls("node_2", "node_3", "node_3")
}

// When the node whose failure stopped the run was deleted since, there is
// nothing to resume: the run fails with node_removed, without executing
// anything (ADR 0013, §6).
func TestExecutorFailsARunWhoseFailedNodeWasRemoved(t *testing.T) {
	e := newExecutorEnv(t)
	workflowID := e.workflow(mvpWorkflow())
	runID := e.run(workflowID, `["bug"]`)
	e.reactor.fail["node_3"] = []error{areanode.Permanent(areanode.CodeTokenRejected, "token revoked")}
	if err := e.try(runID, false); err != nil {
		t.Fatalf("try: %v", err)
	}

	// The user deletes node_3 while the run is held; the scheduler releases
	// it once the service is linked again.
	e.exec("DELETE FROM workflow_node WHERE workflow_id = $1 AND node_id = 'node_3'", workflowID)
	e.exec("UPDATE run SET status = 'queued' WHERE id = $1", runID)
	wantJobCancel(t, e.try(runID, false))

	e.wantRun(runID, "failed", true, []stepState{
		{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
		{Node: "node_2", Status: "succeeded", Attempts: 1},
		{Node: "node_3", Status: "failed", Attempts: 1, Code: "node_removed"},
	})
	e.wantCalls("node_2", "node_3")

	t.Run("moved to the other branch", func(t *testing.T) {
		e := newExecutorEnv(t)
		workflowID := e.workflow(mvpWorkflow())
		runID := e.run(workflowID, `["bug"]`)
		e.reactor.fail["node_3"] = []error{areanode.Permanent(areanode.CodeTokenRejected, "token revoked")}
		if err := e.try(runID, false); err != nil {
			t.Fatalf("try: %v", err)
		}

		// node_3 is still there, but no longer in the branch the run took.
		e.exec("UPDATE workflow_node SET branch = 'else', position = 1 WHERE workflow_id = $1 AND node_id = 'node_3'", workflowID)
		e.exec("UPDATE run SET status = 'queued' WHERE id = $1", runID)
		wantJobCancel(t, e.try(runID, false))

		e.wantRun(runID, "failed", true, []stepState{
			{Node: "node_1", Status: "succeeded", Attempts: 1, Branch: "then"},
			{Node: "node_2", Status: "succeeded", Attempts: 1},
			{Node: "node_3", Status: "failed", Attempts: 1, Code: "node_removed"},
		})
		e.wantCalls("node_2", "node_3")
	})
}
