package workflows

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier runs SQL and opens transactions: a *pgxpool.Pool in the service, a
// *pgx.Conn in tests.
type Querier interface {
	reader
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	BeginTx(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error)
}

// snapshot is the transaction of a read: its queries see one state of the
// database, so that a workflow never comes with the nodes of another version,
// nor without its nodes when it is deleted meanwhile.
var snapshot = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

// reader runs the queries of a read: the pool, or a transaction.
type reader interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PostgresStore keeps the workflows in workflow and workflow_node, one row
// per node (ADR 0007), as the role area_api: it reads the runs and the
// subscriptions, and writes neither (00001, 00010, 00013).
type PostgresStore struct {
	db Querier
}

var _ Store = (*PostgresStore)(nil)

// NewPostgresStore returns a Store that runs its queries on db.
func NewPostgresStore(db Querier) *PostgresStore {
	return &PostgresStore{db: db}
}

// selectWorkflows reads the header of workflows. paused is computed as the
// scheduler computes it: a Subscription of the owner, for a service of a node
// of the workflow, is to reconnect (ADR 0008).
const selectWorkflows = `
	SELECT w.id, w.version, w.name, w.active, w.pause_policy, w.next_node_seq, w.created_at, w.updated_at,
		(SELECT coalesce(bool_or(s.state = 'needs_reconnect'), false)
		FROM subscription s
		WHERE s.user_id = w.user_id AND s.service IN (
			SELECT split_part(n.type, '.', 1) FROM workflow_node n WHERE n.workflow_id = w.id AND n.type IS NOT NULL))
	FROM workflow w`

// selectNodes reads the nodes of workflows, in the order of their branches.
const selectNodes = `
	SELECT n.workflow_id, n.node_id, n.kind, n.branch, n.type, n.params
	FROM workflow_node n JOIN workflow w ON w.id = n.workflow_id`

// runningRuns tells whether a run of a workflow is not over yet: a held run
// does not count (ADR 0013).
const runningRuns = `SELECT EXISTS (SELECT FROM run WHERE workflow_id = $1 AND status IN ('queued', 'running', 'retrying'))`

func (s *PostgresStore) Create(ctx context.Context, userID uuid.UUID, def Definition, nextNodeSeq int) (Workflow, error) {
	var created Workflow
	err := pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO workflow (user_id, name, next_node_seq) VALUES ($1, $2, $3) RETURNING id`,
			userID, def.Name, nextNodeSeq).Scan(&id)
		if err != nil {
			return fmt.Errorf("insert the workflow: %w", err)
		}
		if err := insertNodes(ctx, tx, id, def); err != nil {
			return err
		}
		created, err = get(ctx, tx, userID, id)
		return err
	})
	return created, err
}

func (s *PostgresStore) Get(ctx context.Context, userID, id uuid.UUID) (Workflow, error) {
	var w Workflow
	err := pgx.BeginTxFunc(ctx, s.db, snapshot, func(tx pgx.Tx) error {
		var err error
		w, err = get(ctx, tx, userID, id)
		return err
	})
	return w, err
}

func (s *PostgresStore) List(ctx context.Context, userID uuid.UUID) ([]Workflow, error) {
	var list []Workflow
	err := pgx.BeginTxFunc(ctx, s.db, snapshot, func(tx pgx.Tx) error {
		var err error
		list, err = listOf(ctx, tx, userID)
		return err
	})
	return list, err
}

// listOf reads the workflows of userID with their nodes.
func listOf(ctx context.Context, db reader, userID uuid.UUID) ([]Workflow, error) {
	rows, err := db.Query(ctx, selectWorkflows+` WHERE w.user_id = $1 ORDER BY w.created_at DESC, w.id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list the workflows: %w", err)
	}
	list, err := pgx.CollectRows(rows, scanWorkflow)
	if err != nil {
		return nil, fmt.Errorf("list the workflows: %w", err)
	}
	nodes, err := readNodes(ctx, db, selectNodes+` WHERE w.user_id = $1 ORDER BY n.workflow_id, n.position`, userID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Definition = assemble(list[i].Name, nodes[list[i].ID])
	}
	return list, nil
}

func (s *PostgresStore) Update(ctx context.Context, userID, id uuid.UUID, version int, def Definition, nextNodeSeq int) (Workflow, error) {
	var updated Workflow
	err := pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{}, func(tx pgx.Tx) error {
		current, err := lockForChange(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if current != version {
			return ErrModified
		}
		_, err = tx.Exec(ctx, `
			UPDATE workflow
			SET name = $2, version = version + 1, next_node_seq = GREATEST(next_node_seq, $3), updated_at = now()
			WHERE id = $1`, id, def.Name, nextNodeSeq)
		if err != nil {
			return fmt.Errorf("update the workflow: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM workflow_node WHERE workflow_id = $1`, id); err != nil {
			return fmt.Errorf("delete the nodes: %w", err)
		}
		if err := insertNodes(ctx, tx, id, def); err != nil {
			return err
		}
		updated, err = get(ctx, tx, userID, id)
		return err
	})
	return updated, err
}

func (s *PostgresStore) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := lockForChange(ctx, tx, userID, id); err != nil {
			return err
		}
		// The nodes and the runs, with their steps, go with it: ON DELETE
		// CASCADE, run as the owner of their tables.
		if _, err := tx.Exec(ctx, `DELETE FROM workflow WHERE id = $1`, id); err != nil {
			return fmt.Errorf("delete the workflow: %w", err)
		}
		return nil
	})
}

func (s *PostgresStore) Activate(ctx context.Context, userID, id uuid.UUID, version int) (Workflow, error) {
	tag, err := s.db.Exec(ctx, `
		UPDATE workflow SET active = true, activated_at = now()
		WHERE id = $1 AND user_id = $2 AND version = $3 AND NOT active`, id, userID, version)
	if err != nil {
		return Workflow{}, fmt.Errorf("activate the workflow: %w", err)
	}
	w, err := s.Get(ctx, userID, id)
	if err != nil || tag.RowsAffected() == 1 || w.Active {
		return w, err
	}
	return Workflow{}, ErrModified
}

func (s *PostgresStore) Deactivate(ctx context.Context, userID, id uuid.UUID) (Workflow, error) {
	// activated_at stays: it is rewritten at the next activation.
	return s.updateHeader(ctx, userID, id, `UPDATE workflow SET active = false WHERE id = $1 AND user_id = $2`)
}

func (s *PostgresStore) SetPausePolicy(ctx context.Context, userID, id uuid.UUID, policy PausePolicy) (Workflow, error) {
	return s.updateHeader(ctx, userID, id, `UPDATE workflow SET pause_policy = $3 WHERE id = $1 AND user_id = $2`, string(policy))
}

func (s *PostgresStore) LinkedServices(ctx context.Context, userID uuid.UUID) ([]string, error) {
	rows, err := s.db.Query(ctx, `SELECT service FROM subscription WHERE user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("list the linked services: %w", err)
	}
	services, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list the linked services: %w", err)
	}
	return services, nil
}

// updateHeader runs an UPDATE of one workflow of userID, whose first two
// arguments are its id and userID, and returns the workflow.
func (s *PostgresStore) updateHeader(ctx context.Context, userID, id uuid.UUID, sql string, args ...any) (Workflow, error) {
	tag, err := s.db.Exec(ctx, sql, append([]any{id, userID}, args...)...)
	if err != nil {
		return Workflow{}, fmt.Errorf("update the workflow: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Workflow{}, ErrNotFound
	}
	return s.Get(ctx, userID, id)
}

// lockForChange locks a workflow of userID for a change of its definition,
// and returns its version. It refuses a workflow that is active, or that has
// a run not over yet (ADR 0007, ADR 0013).
func lockForChange(ctx context.Context, tx pgx.Tx, userID, id uuid.UUID) (int, error) {
	var active bool
	var version int
	err := tx.QueryRow(ctx, `SELECT active, version FROM workflow WHERE id = $1 AND user_id = $2 FOR UPDATE`,
		id, userID).Scan(&active, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("lock the workflow: %w", err)
	}
	if active {
		return 0, ErrActive
	}
	var running bool
	if err := tx.QueryRow(ctx, runningRuns, id).Scan(&running); err != nil {
		return 0, fmt.Errorf("look for running runs: %w", err)
	}
	if running {
		return 0, ErrRunning
	}
	return version, nil
}
