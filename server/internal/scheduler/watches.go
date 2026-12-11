package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"area/server/internal/node"
)

// activeTriggers lists, for each active workflow, its trigger with the
// subscription it polls: the one of the workflow's owner for the service of
// the Action (ADR 0008: one per user and per service).
const activeTriggers = `
	SELECT w.id AS workflow_id, w.activated_at, n.type AS action, n.params, s.id AS subscription_id
	FROM workflow w
	JOIN workflow_node n ON n.workflow_id = w.id AND n.kind = 'trigger'
	JOIN subscription s ON s.user_id = w.user_id AND s.service = split_part(n.type, '.', 1)
	WHERE w.active`

// syncWatches creates a watch for each active trigger that has none, with a
// cursor at the earliest activation of its workflows, and deletes the
// watches that no active workflow uses any more.
func (s *Scheduler) syncWatches(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO watch (subscription_id, action, params, cursor)
			SELECT subscription_id, action, params, min(activated_at)
			FROM (`+activeTriggers+`) t
			GROUP BY subscription_id, action, params
			ON CONFLICT (subscription_id, action, params) DO NOTHING`)
		if err != nil {
			return fmt.Errorf("create the watches: %w", err)
		}
		_, err = tx.Exec(ctx, `
			DELETE FROM watch wa
			WHERE NOT EXISTS (
				SELECT FROM (`+activeTriggers+`) t
				WHERE t.subscription_id = wa.subscription_id AND t.action = wa.action AND t.params = wa.params)`)
		if err != nil {
			return fmt.Errorf("delete the unused watches: %w", err)
		}
		return nil
	})
}

// pollableWatches lists the watches whose subscription is usable. While a
// subscription is to reconnect, its watches are not polled and their cursor
// does not move: at the reconnection, polling resumes from it (ADR 0010).
func (s *Scheduler) pollableWatches(ctx context.Context) ([]Watch, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT wa.id, wa.subscription_id, wa.action, wa.params, wa.cursor
		FROM watch wa JOIN subscription s ON s.id = wa.subscription_id
		WHERE s.state = 'active'
		ORDER BY wa.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Watch, error) {
		var w Watch
		err := row.Scan(&w.ID, &w.SubscriptionID, &w.Action, &w.Params, &w.Cursor)
		return w, err
	})
}

// pollWatch polls one watch, from its cursor minus the margin, but never
// before the retention window: an older item would come back as new once its
// occurrence is purged. In one transaction, it records the items, creates
// the runs that are missing, queues them, and moves the cursor to start. If
// it fails, nothing is written, and the next cycle reads the same items
// again.
func (s *Scheduler) pollWatch(ctx context.Context, w Watch, start, cutoff time.Time) error {
	since := w.Cursor.Add(-s.settings.PollMargin)
	if since.Before(cutoff) {
		since = cutoff
	}
	result, err := s.poll(ctx, w, since)
	if err != nil {
		return errors.New(actionError(err))
	}
	for _, rejected := range result.Rejected {
		s.logger.Warn("item left out: it does not match the declaration of the Action",
			slog.String("watch_id", w.ID.String()), slog.String("action", w.Action),
			slog.String("item_id", rejected.ID), slog.String("reason", rejected.Reason))
	}

	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var queued []uuid.UUID
		for _, occ := range result.Occurrences {
			if occ.At.Before(cutoff) {
				continue
			}
			ids, err := s.recordOccurrence(ctx, tx, w, occ)
			if err != nil {
				return err
			}
			queued = append(queued, ids...)
		}
		if err := s.queueRuns(ctx, tx, queued); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE watch SET cursor = $2 WHERE id = $1", w.ID, start)
		if err != nil {
			return fmt.Errorf("move the cursor: %w", err)
		}
		return nil
	})
}

// recordOccurrence records an item once per watch, then creates the runs it
// is missing, and returns the ids of the runs to queue.
func (s *Scheduler) recordOccurrence(ctx context.Context, tx pgx.Tx, w Watch, occ node.Occurrence) ([]uuid.UUID, error) {
	// The occurrence keeps the date of its first sight.
	var occurrenceID uuid.UUID
	var occurredAt time.Time
	err := tx.QueryRow(ctx, `
		WITH inserted AS (
			INSERT INTO occurrence (watch_id, external_id, occurred_at) VALUES ($1, $2, $3)
			ON CONFLICT (watch_id, external_id) DO NOTHING
			RETURNING id, occurred_at)
		SELECT id, occurred_at FROM inserted
		UNION ALL
		SELECT id, occurred_at FROM occurrence WHERE watch_id = $1 AND external_id = $2
		LIMIT 1`, w.ID, occ.ID, occ.At).Scan(&occurrenceID, &occurredAt)
	if err != nil {
		return nil, fmt.Errorf("record the occurrence: %w", err)
	}
	outputs, err := json.Marshal(occ.Outputs)
	if err != nil {
		return nil, fmt.Errorf("encode the trigger outputs: %w", err)
	}
	return createRuns(ctx, tx, w.ID, occurrenceID, occurredAt, outputs)
}

// createRuns creates the run of each active workflow of the watch for which
// the item is not older than its threshold (ADR 0010):
//   - set to process: its activation;
//   - set to ignore: the latest of its activation and of the reconnected_at
//     of every subscription it uses, trigger and reactions.
//
// The run of a workflow paused by the subscription of a reaction is held,
// without a job: without it, the cursor would move past the item and lose it.
// The others are queued. A run that exists already is left as it is.
func createRuns(ctx context.Context, tx pgx.Tx, watchID, occurrenceID uuid.UUID, occurredAt time.Time, outputs []byte) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
		INSERT INTO run (workflow_id, occurrence_id, status, trigger_type, trigger_outputs, occurred_at)
		SELECT w.id, $2, CASE WHEN subs.paused THEN 'held' ELSE 'queued' END, n.type, $3, $4
		FROM watch wa
		JOIN subscription ts ON ts.id = wa.subscription_id
		JOIN workflow w ON w.user_id = ts.user_id AND w.active
		JOIN workflow_node n ON n.workflow_id = w.id AND n.kind = 'trigger'
			AND n.type = wa.action AND n.params = wa.params
		CROSS JOIN LATERAL (`+workflowSubscriptions+`) subs
		WHERE wa.id = $1
			AND $4 >= CASE w.pause_policy
				WHEN 'ignore' THEN GREATEST(w.activated_at, subs.reconnected_at)
				ELSE w.activated_at END
		ON CONFLICT (workflow_id, occurrence_id) DO NOTHING
		RETURNING id, status`, watchID, occurrenceID, outputs, occurredAt)
	if err != nil {
		return nil, fmt.Errorf("create the runs: %w", err)
	}
	return queuedRuns(rows)
}

// workflowSubscriptions sums up the subscriptions that the workflow w uses,
// one per service of its nodes: paused if one is to reconnect, and the latest
// reconnection. GREATEST ignores a NULL reconnected_at.
const workflowSubscriptions = `
	SELECT coalesce(bool_or(s.state = 'needs_reconnect'), false) AS paused,
		max(s.reconnected_at) AS reconnected_at
	FROM subscription s
	WHERE s.user_id = w.user_id
		AND s.service IN (SELECT split_part(wn.type, '.', 1) FROM workflow_node wn
			WHERE wn.workflow_id = w.id AND wn.type IS NOT NULL)`

// queuedRuns reads the id and status of the runs a statement returned, and
// keeps the ids of the queued ones.
func queuedRuns(rows pgx.Rows) ([]uuid.UUID, error) {
	var queued []uuid.UUID
	var id uuid.UUID
	var status string
	_, err := pgx.ForEachRow(rows, []any{&id, &status}, func() error {
		if status == "queued" {
			queued = append(queued, id)
		}
		return nil
	})
	return queued, err
}
