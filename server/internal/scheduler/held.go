package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// releaseHeld settles the held runs, in one transaction (ADR 0010):
//   - a held run whose item is older than the retention window is ignored,
//     whatever the pause setting, so that the burst at a reconnection stays
//     bounded by the window;
//   - once no subscription pauses its workflow, a held run follows the pause
//     setting: queued with process, ignored with ignore. If the workflow is
//     inactive at that moment, the run is ignored whatever the setting: what
//     comes while it is inactive is ignored (ADR 0013). A workflow
//     deactivated then activated again during the pause is active at the
//     reconnection, so its runs go on.
func (s *Scheduler) releaseHeld(ctx context.Context, cutoff time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE run SET status = 'ignored', finished_at = now()
			WHERE status = 'held' AND occurred_at < $1`, cutoff)
		if err != nil {
			return fmt.Errorf("ignore the held runs past the retention: %w", err)
		}
		rows, err := tx.Query(ctx, `
			UPDATE run r SET
				status = CASE WHEN w.active AND w.pause_policy = 'process' THEN 'queued' ELSE 'ignored' END,
				finished_at = CASE WHEN w.active AND w.pause_policy = 'process' THEN NULL ELSE now() END
			FROM workflow w
			CROSS JOIN LATERAL (`+workflowSubscriptions+`) subs
			WHERE r.status = 'held' AND w.id = r.workflow_id AND NOT subs.paused
			RETURNING r.id, r.status`)
		if err != nil {
			return fmt.Errorf("release the held runs: %w", err)
		}
		queued, err := queuedRuns(rows)
		if err != nil {
			return fmt.Errorf("release the held runs: %w", err)
		}
		return s.queueRuns(ctx, tx, queued)
	})
}

// purge deletes the occurrences older than the retention window. Their runs
// stay, with occurrence_id set to NULL (ADR 0010).
func (s *Scheduler) purge(ctx context.Context, cutoff time.Time) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM occurrence WHERE occurred_at < $1", cutoff)
	return err
}
