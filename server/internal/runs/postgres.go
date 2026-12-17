package runs

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Querier runs SQL and opens transactions: a *pgxpool.Pool in the service, a
// *pgx.Conn in tests.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	BeginTx(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error)
}

// snapshot is the transaction of Get: the run and its steps come from one
// state of the database, even when the worker writes a step meanwhile.
var snapshot = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

// PostgresStore reads the runs in run and run_step as the role area_api,
// which may only read them (00013, 00015).
type PostgresStore struct {
	db Querier
}

var _ Store = (*PostgresStore)(nil)

// NewPostgresStore returns a Store that runs its queries on db.
func NewPostgresStore(db Querier) *PostgresStore {
	return &PostgresStore{db: db}
}

// selectSummaries reads the runs of the workflows of a user ($1), the latest
// first. List adds its filters after the WHERE, then the order and the limit.
// run_history_idx gives that order for one workflow only: without a
// workflow_id, no index gives it across the workflows of the user, and each
// page reads all their runs to keep the latest ones (accepted for M3).
const selectSummaries = `
	SELECT r.id, r.workflow_id, w.name, r.status, r.created_at, r.finished_at
	FROM run r JOIN workflow w ON w.id = r.workflow_id
	WHERE w.user_id = $1`

func (s *PostgresStore) List(ctx context.Context, userID uuid.UUID, filter Filter, after *Position, n int) ([]Summary, error) {
	// Only placeholders go into the query, never a value: the values go in
	// args. Each filter is written only when set, rather than as
	// "$2 IS NULL OR …", so that the plan of a list by workflow can use
	// run_history_idx.
	query := strings.Builder{}
	query.WriteString(selectSummaries)
	args := []any{userID}
	if filter.WorkflowID != nil {
		args = append(args, *filter.WorkflowID)
		fmt.Fprintf(&query, " AND r.workflow_id = $%d", len(args))
	}
	if filter.Status != nil {
		args = append(args, *filter.Status)
		fmt.Fprintf(&query, " AND r.status = $%d", len(args))
	}
	if after != nil {
		args = append(args, after.CreatedAt, after.ID)
		fmt.Fprintf(&query, " AND (r.created_at, r.id) < ($%d, $%d)", len(args)-1, len(args))
	}
	args = append(args, n)
	fmt.Fprintf(&query, " ORDER BY r.created_at DESC, r.id DESC LIMIT $%d", len(args))

	rows, err := s.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Summary, error) {
		var r Summary
		err := row.Scan(&r.ID, &r.WorkflowID, &r.WorkflowName, &r.Status, &r.CreatedAt, &r.FinishedAt)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	return list, nil
}

// selectRun reads a run ($1) of a workflow of a user ($2).
const selectRun = `
	SELECT r.id, r.workflow_id, w.name, r.status, r.created_at, r.finished_at, r.trigger_type, r.trigger_outputs
	FROM run r JOIN workflow w ON w.id = r.workflow_id
	WHERE r.id = $1 AND w.user_id = $2`

// selectSteps reads the steps of a run ($1), in the order of execution.
const selectSteps = `
	SELECT node_id, kind, node_type, status, attempts, started_at, finished_at, outputs, missing_values,
		branch, left_missing, error_code, error_message
	FROM run_step
	WHERE run_id = $1
	ORDER BY seq`

func (s *PostgresStore) Get(ctx context.Context, userID, id uuid.UUID) (Run, error) {
	var run Run
	err := pgx.BeginTxFunc(ctx, s.db, snapshot, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, selectRun, id, userID).Scan(&run.ID, &run.WorkflowID, &run.WorkflowName,
			&run.Status, &run.CreatedAt, &run.FinishedAt, &run.TriggerType, &run.TriggerOutputs)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read the run: %w", err)
		}
		rows, err := tx.Query(ctx, selectSteps, id)
		if err != nil {
			return fmt.Errorf("read the steps: %w", err)
		}
		run.Steps, err = pgx.CollectRows(rows, scanStep)
		if err != nil {
			return fmt.Errorf("read the steps: %w", err)
		}
		return nil
	})
	if err != nil {
		return Run{}, err
	}
	return run, nil
}

func scanStep(row pgx.CollectableRow) (Step, error) {
	var (
		step                Step
		errorCode, errorMsg *string
	)
	err := row.Scan(&step.NodeID, &step.Kind, &step.NodeType, &step.Status, &step.Attempts, &step.StartedAt,
		&step.FinishedAt, &step.Outputs, &step.MissingValues, &step.Branch, &step.LeftMissing, &errorCode, &errorMsg)
	if err != nil {
		return Step{}, err
	}
	// The schema sets both or neither (error_when_failed).
	if errorCode != nil && errorMsg != nil {
		step.Error = &StepError{Code: *errorCode, Message: *errorMsg}
	}
	return step, nil
}
