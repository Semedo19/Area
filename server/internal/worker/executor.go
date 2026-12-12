package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"area/server/internal/node"
)

// Codes of the failures that the worker finds itself (StepErrorCode of the
// contract, ADR 0013). The other codes come from the nodes.
const (
	codeConnectorsUnavailable = "connectors_unavailable"
	codeNodeRemoved           = "node_removed"
)

// recordTimeout bounds a write that ends a node or a try. Such a write runs
// even when the context of the try is over: River cut the try
// (jobs.RunTimeout), or the worker is stopping. Otherwise the run would stay
// running, with no step for its node. At a stop, the worker waits for it
// (cancelTimeout). If the worker dies before the write ends, River takes the
// job back only after RescueStuckJobsAfter (one hour by default), and the run
// resumes at the same node; on the last try, River gives the job up, and the
// run stays running until the periodic task of worker_lost catches it
// (failure-semantics.md, section 8).
const recordTimeout = 2 * time.Second

// recording returns the context of such a write.
func recording(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
}

// Reactor executes a REAction for the owner of the workflow. The connectors
// service does it, with the user's delegated token: the worker never holds
// one (ADR 0005). Its error is a *node.Error when the connectors classified
// the failure. Any other error comes from the call to the connectors itself
// (unreachable, refused, out of time): it is logged, never recorded in the
// run, and never quotes a third-party service.
type Reactor func(ctx context.Context, call ReactionCall) (node.Values, error)

// ReactionCall is one REAction to execute.
type ReactionCall struct {
	RunID    uuid.UUID // with NodeID, ties the logs of the worker and the connectors together
	NodeID   string
	UserID   uuid.UUID
	NodeType string
	Params   map[string]any // after key path substitution (ADR 0009)
}

// NewExecutor returns the run executor of ADR 0013
// (docs/architecture/failure-semantics.md, §4). On each try, it takes the
// run, walks the path of the current definition of its workflow, executes
// every node that has no succeeded step, and records each step as soon as
// its node ends. registry holds the declarations of the node types: it
// substitutes the key paths and evaluates the condition. react executes the
// REActions.
func NewExecutor(pool *pgxpool.Pool, registry *node.Registry, react Reactor, logger *slog.Logger) Executor {
	e := &executor{pool: pool, registry: registry, react: react, logger: logger}
	return e.execute
}

type executor struct {
	pool     *pgxpool.Pool
	registry *node.Registry
	react    Reactor
	logger   *slog.Logger
}

// wfNode is a node of the current definition of the workflow.
type wfNode struct {
	id, kind, branch, typ string
	params                map[string]any
}

// definition is the current definition of a workflow, as the path reads it.
type definition struct {
	userID      uuid.UUID
	triggerType string
	main        []wfNode            // the reactions of the main chain, then the condition, if any
	branches    map[string][]wfNode // the reactions of "then" and "else", in order
}

// step is the recorded result of a node in the run.
type step struct {
	status   string
	attempts int
	nodeType string
	outputs  map[string]any
	branch   string
}

// run is the state of one try of a run.
type run struct {
	id         uuid.UUID
	workflowID uuid.UUID
	triggerOut map[string]any // read with the trigger type of the current definition
	def        definition
	steps      map[string]step
}

func (e *executor) execute(ctx context.Context, job Job) error {
	r, taken, err := e.take(ctx, job.RunID)
	if err != nil {
		return err
	}
	if !taken {
		// Already over, held, or deleted with its workflow: a run that ended
		// is never executed again (ADR 0013, §4).
		e.logger.Info("run not executed: not waiting for the worker", slog.String("run_id", job.RunID.String()))
		return nil
	}
	if r.def, err = e.loadDefinition(ctx, r.workflowID); err != nil {
		return err
	}
	if r.steps, err = e.loadSteps(ctx, r.id); err != nil {
		return err
	}
	if removed, ok := r.removedFailedNode(); ok {
		return e.stopRemoved(ctx, r, removed)
	}
	return e.walk(ctx, job, r)
}

// take moves the run to running, only if it waits for the worker: queued,
// retrying, or running when a try was cut (ADR 0013, §4).
func (e *executor) take(ctx context.Context, runID uuid.UUID) (*run, bool, error) {
	r := &run{id: runID}
	err := e.pool.QueryRow(ctx, `
		UPDATE run SET status = 'running'
		WHERE id = $1 AND status IN ('queued', 'retrying', 'running')
		RETURNING workflow_id, trigger_outputs`, runID).
		Scan(&r.workflowID, &r.triggerOut)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("take run %s: %w", runID, err)
	}
	return r, true, nil
}

func (e *executor) loadDefinition(ctx context.Context, workflowID uuid.UUID) (definition, error) {
	rows, err := e.pool.Query(ctx, `
		SELECT w.user_id, n.node_id, n.kind, n.branch, coalesce(n.type, ''), n.params
		FROM workflow w JOIN workflow_node n ON n.workflow_id = w.id
		WHERE w.id = $1
		ORDER BY n.branch, n.position`, workflowID)
	if err != nil {
		return definition{}, fmt.Errorf("read workflow %s: %w", workflowID, err)
	}
	defer rows.Close()
	def := definition{branches: map[string][]wfNode{}}
	var condition *wfNode
	for rows.Next() {
		var n wfNode
		if err := rows.Scan(&def.userID, &n.id, &n.kind, &n.branch, &n.typ, &n.params); err != nil {
			return definition{}, fmt.Errorf("read workflow %s: %w", workflowID, err)
		}
		switch {
		case n.kind == "trigger":
			def.triggerType = n.typ
		case n.kind == "condition":
			condition = &n
		case n.branch == "main":
			def.main = append(def.main, n)
		default:
			def.branches[n.branch] = append(def.branches[n.branch], n)
		}
	}
	if err := rows.Err(); err != nil {
		return definition{}, fmt.Errorf("read workflow %s: %w", workflowID, err)
	}
	// The condition is always last of the main chain (ADR 0007).
	if condition != nil {
		def.main = append(def.main, *condition)
	}
	return def, nil
}

func (e *executor) loadSteps(ctx context.Context, runID uuid.UUID) (map[string]step, error) {
	rows, err := e.pool.Query(ctx, `
		SELECT node_id, status, attempts, coalesce(node_type, ''), outputs, coalesce(branch, '')
		FROM run_step WHERE run_id = $1`, runID)
	if err != nil {
		return nil, fmt.Errorf("read the steps of run %s: %w", runID, err)
	}
	defer rows.Close()
	steps := map[string]step{}
	for rows.Next() {
		var id string
		var s step
		if err := rows.Scan(&id, &s.status, &s.attempts, &s.nodeType, &s.outputs, &s.branch); err != nil {
			return nil, fmt.Errorf("read the steps of run %s: %w", runID, err)
		}
		steps[id] = s
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the steps of run %s: %w", runID, err)
	}
	return steps, nil
}

// removedFailedNode returns the node whose failure stopped the run, when the
// current definition no longer has it on the path the run took: deleted, or
// moved out of the branch the condition chose (ADR 0013, §6 and §7).
func (r *run) removedFailedNode() (string, bool) {
	reachable := map[string]bool{}
	for _, n := range r.def.main {
		reachable[n.id] = true
		if s := r.steps[n.id]; n.kind == "condition" && s.status == "succeeded" {
			for _, b := range r.def.branches[s.branch] {
				reachable[b.id] = true
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(r.steps)) {
		if r.steps[id].status == "failed" && !reachable[id] {
			return id, true
		}
	}
	return "", false
}

// stopRemoved ends the run in the dead letter without executing anything:
// there is nothing left to resume.
func (e *executor) stopRemoved(ctx context.Context, r *run, nodeID string) error {
	failure := node.Permanent(codeNodeRemoved, "the failed node was deleted, or is no longer in the branch the run took")
	ctx, cancel := recording(ctx)
	defer cancel()
	err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE run_step SET error_code = $3, error_message = $4
			WHERE run_id = $1 AND node_id = $2`, r.id, nodeID, failure.Code, failure.Message); err != nil {
			return err
		}
		return endRun(ctx, tx, r.id, "failed")
	})
	if err != nil {
		return fmt.Errorf("stop run %s: %w", r.id, err)
	}
	e.logger.Info("run ended", slog.String("run_id", r.id.String()), slog.String("status", "failed"),
		slog.String("node_id", nodeID), slog.String("error_code", failure.Code))
	return river.JobCancel(failure)
}

// walk executes the path: the main chain, then the branch the condition
// takes. It stops at the first failure.
func (e *executor) walk(ctx context.Context, job Job, r *run) error {
	scope := node.Scope{"trigger": e.published(node.KindAction, r.def.triggerType, r.triggerOut, true)}
	path := slices.Clone(r.def.main)
	for i := 0; i < len(path); i++ {
		n := path[i]
		done := r.steps[n.id]
		started := time.Now()
		var failure *node.Error
		var err error
		switch {
		case n.kind == "condition" && done.status == "succeeded":
			// A condition that succeeded is not evaluated again: the run keeps
			// its branch (ADR 0013, §7).
			path = append(path, r.def.branches[done.branch]...)
		case n.kind == "condition":
			var branch node.Branch
			branch, failure, err = e.evaluate(ctx, r, n, done, started, scope)
			if failure == nil {
				path = append(path, r.def.branches[string(branch)]...)
			}
		case done.status == "succeeded":
			// Read again: values recorded by an earlier try may follow an older
			// declaration (ADR 0013, §7). Unchanged, Outdated has no effect.
			scope[n.id] = e.published(node.KindReaction, n.typ, done.outputs, true)
		default:
			var out node.Values
			out, failure, err = e.execReaction(ctx, r, n, done, started, scope)
			if failure == nil {
				scope[n.id] = e.published(node.KindReaction, n.typ, out, false)
			}
		}
		if err != nil {
			// Our own failure, not the node's: the run stays running, and River
			// tries the job again, which takes it back (ADR 0013, §4).
			return err
		}
		if failure != nil {
			return e.fail(ctx, job, r, n, done, started, failure, path[i+1:])
		}
	}
	rctx, cancel := recording(ctx)
	defer cancel()
	if err := pgx.BeginFunc(rctx, e.pool, func(tx pgx.Tx) error { return endRun(rctx, tx, r.id, "succeeded") }); err != nil {
		return fmt.Errorf("end run %s: %w", r.id, err)
	}
	e.logger.Info("run ended", slog.String("run_id", r.id.String()), slog.String("status", "succeeded"))
	return nil
}

// execReaction substitutes the key paths of a REAction, executes it, and
// records its succeeded step at once, in its own transaction. It returns
// the failure of the node, or an error of the worker itself.
func (e *executor) execReaction(ctx context.Context, r *run, n wfNode, done step, started time.Time, scope node.Scope) (node.Values, *node.Error, error) {
	params, missing, err := e.registry.Substitute(n.typ, n.params, scope)
	if err != nil {
		return nil, classify(ctx, err), nil
	}
	out, err := e.react(ctx, ReactionCall{RunID: r.id, NodeID: n.id, UserID: r.def.userID, NodeType: n.typ, Params: params})
	if err != nil {
		failure := classify(ctx, err)
		if !errors.As(err, new(*node.Error)) {
			// Not the node's failure: a wrong CONNECTORS_TOKEN, for one,
			// would otherwise fail every run without a trace.
			e.logger.Warn("REAction not executed: the call to the connectors failed",
				slog.String("run_id", r.id.String()), slog.String("node_id", n.id),
				slog.String("error_code", failure.Code), slog.Any("error", err))
		}
		return nil, failure, nil
	}
	if out == nil {
		out = node.Values{}
	}
	// Recorded even if the try is over: the REAction is done.
	rctx, cancel := recording(ctx)
	defer cancel()
	err = saveStep(rctx, e.pool, r.id, stepRow{
		nodeID: n.id, kind: "reaction", nodeType: n.typ, status: "succeeded", attempts: done.attempts + 1,
		startedAt: &started, finishedAt: now(), outputs: out, missing: missing,
	})
	if err != nil {
		// The reaction is done, but not recorded: the next try does it again,
		// a duplicate after an unknown outcome, as ADR 0013 accepts (§10).
		return nil, nil, fmt.Errorf("run %s: %w", r.id, err)
	}
	return out, nil, nil
}

// evaluate evaluates the condition and records its succeeded step.
func (e *executor) evaluate(ctx context.Context, r *run, n wfNode, done step, started time.Time, scope node.Scope) (node.Branch, *node.Error, error) {
	c := node.Condition{}
	c.Left, _ = n.params["left"].(string)
	c.Operator, _ = n.params["operator"].(string)
	if right, ok := n.params["right"].(string); ok {
		c.Right = &right
	}
	result, err := e.registry.EvaluateCondition(c, scope)
	if err != nil {
		return "", classify(ctx, err), nil
	}
	rctx, cancel := recording(ctx)
	defer cancel()
	err = saveStep(rctx, e.pool, r.id, stepRow{
		nodeID: n.id, kind: "condition", status: "succeeded", attempts: done.attempts + 1,
		startedAt: &started, finishedAt: now(), branch: string(result.Branch), leftMissing: &result.LeftMissing,
	})
	if err != nil {
		return "", nil, fmt.Errorf("run %s: %w", r.id, err)
	}
	return result.Branch, nil, nil
}

// fail records the failed step and ends the try as ADR 0013 says (§4):
//   - token rejected: the run waits for the service to be linked again
//     (held); the following nodes get no step;
//   - temporary with tries left: the run is retrying, and River tries the
//     job again;
//   - otherwise: the run goes to the dead letter, and the following nodes of
//     the path that have not succeeded are skipped. Before the condition,
//     the path ends with it: no reaction of the branches gets a step.
func (e *executor) fail(ctx context.Context, job Job, r *run, n wfNode, done step, started time.Time, failure *node.Error, rest []wfNode) error {
	failed := stepRow{
		nodeID: n.id, kind: n.kind, nodeType: n.typ, status: "failed", attempts: done.attempts + 1,
		startedAt: &started, finishedAt: now(), errCode: failure.Code, errMessage: failure.Message,
	}
	status := "failed"
	switch {
	case failure.Code == node.CodeTokenRejected:
		status = "held"
	case failure.Retryable && !job.Last:
		status = "retrying"
	}
	// The failure may be the end of the try itself (timeout): it is recorded
	// all the same.
	ctx, cancel := recording(ctx)
	defer cancel()
	err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		if err := saveStep(ctx, tx, r.id, failed); err != nil {
			return err
		}
		if status == "failed" {
			for _, next := range rest {
				if r.steps[next.id].status == "succeeded" {
					continue
				}
				if err := saveStep(ctx, tx, r.id, stepRow{nodeID: next.id, kind: next.kind, nodeType: next.typ, status: "skipped"}); err != nil {
					return err
				}
			}
		}
		return endRun(ctx, tx, r.id, status)
	})
	if err != nil {
		return fmt.Errorf("record the failure of run %s: %w", r.id, err)
	}
	e.logger.Info("run ended", slog.String("run_id", r.id.String()), slog.String("status", status),
		slog.String("node_id", n.id), slog.String("error_code", failure.Code))
	switch status {
	case "retrying":
		return failure
	case "failed":
		return river.JobCancel(failure)
	default:
		// held: the scheduler queues a new job when the service is linked
		// again (ADR 0010).
		return nil
	}
}

// published returns what a node published, read in the canonical form of
// the current declaration of its type. The values went through JSON, in the
// run or in a step, where a datetime is RFC 3339 text: it is read back as a
// time. A value that does not fit its declaration is left as is: in an
// Outdated node it counts as missing (ADR 0009).
func (e *executor) published(kind node.Kind, typeID string, values map[string]any, outdated bool) node.Published {
	out := node.Values(maps.Clone(values))
	if out == nil {
		out = node.Values{}
	}
	if spec, ok := e.registry.Lookup(kind, typeID); ok {
		for _, o := range spec.Outputs {
			text, isText := out[o.ID].(string)
			if o.Type != node.TypeDatetime || !isText {
				continue
			}
			if t, err := time.Parse(time.RFC3339Nano, text); err == nil {
				out[o.ID] = t
			}
		}
	}
	return node.Published{Type: typeID, Values: out, Outdated: outdated}
}

// classify returns the failure of a node: the one the connectors or the
// registry classified, if any. Otherwise the call to the connectors failed:
// out of time when the try is over (River cut it after jobs.RunTimeout, or
// the worker is stopping) or the call timed out, unavailable for anything
// else. Both are temporary. The text of err is never recorded.
func classify(ctx context.Context, err error) *node.Error {
	var failure *node.Error
	var netErr net.Error
	switch {
	case errors.As(err, &failure):
		return failure
	case ctx.Err() != nil, errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled),
		errors.As(err, &netErr) && netErr.Timeout():
		return node.Temporary(node.CodeTimeout, "the run ran out of time, or the worker stopped")
	default:
		return node.Temporary(codeConnectorsUnavailable, "the connectors service could not be reached")
	}
}

func now() *time.Time {
	t := time.Now()
	return &t
}

// execer is met by the pool and by a transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// stepRow is one row of run_step. Empty texts and nil pointers are NULL.
type stepRow struct {
	nodeID, kind, nodeType, status string
	attempts                       int
	startedAt, finishedAt          *time.Time
	outputs                        node.Values
	missing                        []string
	branch                         string
	leftMissing                    *bool
	errCode, errMessage            string
}

// saveStep records a step, or replaces the step of the same node, which
// keeps its place in the run.
func saveStep(ctx context.Context, db execer, runID uuid.UUID, s stepRow) error {
	var outputs any // NULL, not the JSON null
	if s.outputs != nil {
		outputs = s.outputs
	}
	missing := s.missing
	if missing == nil {
		missing = []string{}
	}
	_, err := db.Exec(ctx, `
		INSERT INTO run_step (run_id, node_id, seq, kind, node_type, status, attempts, started_at, finished_at,
			outputs, missing_values, branch, left_missing, error_code, error_message)
		VALUES ($1, $2, (SELECT coalesce(max(seq), 0) + 1 FROM run_step WHERE run_id = $1), $3, NULLIF($4, ''), $5, $6,
			$7, $8, $9, $10, NULLIF($11, ''), $12, NULLIF($13, ''), NULLIF($14, ''))
		ON CONFLICT (run_id, node_id) DO UPDATE SET
			kind = excluded.kind, node_type = excluded.node_type, status = excluded.status,
			attempts = excluded.attempts, started_at = excluded.started_at, finished_at = excluded.finished_at,
			outputs = excluded.outputs, missing_values = excluded.missing_values, branch = excluded.branch,
			left_missing = excluded.left_missing, error_code = excluded.error_code,
			error_message = excluded.error_message`,
		runID, s.nodeID, s.kind, s.nodeType, s.status, s.attempts, s.startedAt, s.finishedAt,
		outputs, missing, s.branch, s.leftMissing, s.errCode, s.errMessage)
	if err != nil {
		return fmt.Errorf("record step %s: %w", s.nodeID, err)
	}
	return nil
}

// endRun writes the status of the run at the end of a try, with its end
// date when the run is over.
func endRun(ctx context.Context, tx pgx.Tx, runID uuid.UUID, status string) error {
	tag, err := tx.Exec(ctx, `
		UPDATE run SET status = $2,
			finished_at = CASE WHEN $2 IN ('succeeded', 'failed') THEN now() END
		WHERE id = $1 AND status = 'running'`, runID, status)
	if err != nil {
		return fmt.Errorf("set run %s %s: %w", runID, status, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("set run %s %s: the run is no longer running", runID, status)
	}
	return nil
}
