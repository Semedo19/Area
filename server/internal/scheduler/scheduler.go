// Package scheduler polls the Actions and turns each new item into runs
// (ADR 0010). Every cycle, it:
//   - creates a watch for each active trigger that has none, and deletes the
//     watches left without an active workflow;
//   - polls each watch whose subscription is usable, records the items once
//     per watch, creates the runs that are missing, with their River jobs,
//     and moves the cursor, all in one transaction;
//   - releases the held runs of the workflows no longer paused, as their
//     pause setting says, and ignores the ones older than the retention;
//   - purges the occurrences older than the retention.
//
// It runs as a single instance (ADR 0005). Were it started twice, the UNIQUE
// constraints of ADR 0010 would absorb the duplicates.
//
// Known limit: a watch always has a subscription. The trigger of a service
// without one (subscription none in the catalogue, or an Action of the shared
// Discord bot, #85) gets no watch: it is never polled, and its workflow never
// starts, without any error (docs/architecture/persistence-model.md).
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"area/server/internal/jobs"
	"area/server/internal/node"
)

// Watch is what the scheduler polls: one Action of one subscription, with
// the trigger's parameters.
type Watch struct {
	ID             uuid.UUID
	SubscriptionID uuid.UUID
	Action         string
	Params         map[string]any
	Cursor         time.Time
}

// Poller asks the Action of a watch for its items at or after since. The
// connectors service does it for real, with the user's delegated token
// (ADR 0005, ADR 0008).
type Poller func(ctx context.Context, w Watch, since time.Time) (node.PollResult, error)

// errNoConnectors ends every poll while the connectors are not wired.
var errNoConnectors = errors.New("polling through the connectors service is not wired yet")

// MissingPoller stands in for the connectors until the scheduler can reach
// them: every poll fails, the cursors stay where they are, and nothing is
// lost.
func MissingPoller() Poller {
	return func(context.Context, Watch, time.Time) (node.PollResult, error) {
		return node.PollResult{}, errNoConnectors
	}
}

// Settings are the timings of the scheduler (config.Scheduler).
type Settings struct {
	Interval   time.Duration
	PollMargin time.Duration
	Retention  time.Duration
}

// Scheduler is the polling loop, connected as area_scheduler.
type Scheduler struct {
	pool     *pgxpool.Pool
	queue    *river.Client[pgx.Tx]
	poll     Poller
	settings Settings
	logger   *slog.Logger
}

// New returns a scheduler that queues the runs in River through pool.
func New(pool *pgxpool.Pool, poll Poller, settings Settings, logger *slog.Logger) (*Scheduler, error) {
	// An insert-only client: no queue, no worker.
	queue, err := river.NewClient(riverpgxv5.New(pool), &river.Config{Logger: logger})
	if err != nil {
		return nil, fmt.Errorf("create the River client: %w", err)
	}
	return &Scheduler{pool: pool, queue: queue, poll: poll, settings: settings, logger: logger}, nil
}

// Run runs a cycle at once, then every Interval, until ctx is cancelled. A
// failed cycle is logged and the next one tries again.
func (s *Scheduler) Run(ctx context.Context) error {
	s.logger.Info("scheduler started", slog.String("interval", s.settings.Interval.String()))
	ticker := time.NewTicker(s.settings.Interval)
	defer ticker.Stop()
	for {
		if err := s.Cycle(ctx); err != nil && ctx.Err() == nil {
			s.logger.Error("cycle failed", slog.Any("error", err))
		}
		select {
		case <-ctx.Done():
			s.logger.Info("scheduler stopped")
			return nil
		case <-ticker.C:
		}
	}
}

// Cycle runs one cycle. A watch that fails to poll is logged and does not
// stop the others; the other steps return their error.
func (s *Scheduler) Cycle(ctx context.Context) error {
	start := time.Now()
	cutoff := start.Add(-s.settings.Retention)
	if err := s.syncWatches(ctx); err != nil {
		return fmt.Errorf("sync the watches: %w", err)
	}
	watches, err := s.pollableWatches(ctx)
	if err != nil {
		return fmt.Errorf("list the watches: %w", err)
	}
	for _, w := range watches {
		if err := s.pollWatch(ctx, w, start, cutoff); err != nil {
			s.logger.Error("poll failed", slog.String("watch_id", w.ID.String()),
				slog.String("action", w.Action), slog.Any("error", err))
		}
	}
	if err := s.releaseHeld(ctx, cutoff); err != nil {
		return fmt.Errorf("release the held runs: %w", err)
	}
	if err := s.purge(ctx, cutoff); err != nil {
		return fmt.Errorf("purge the occurrences: %w", err)
	}
	return nil
}

// actionError returns the text of a failed poll fit for the logs. An error
// of the Action that is not a *node.Error may quote a URL holding a secret,
// so only its kind is kept (node.Registry.Execute does the same).
func actionError(err error) string {
	var nodeErr *node.Error
	switch {
	case errors.As(err, &nodeErr):
		return nodeErr.Error()
	case errors.Is(err, errNoConnectors), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err.Error()
	default:
		return "error of the Action, text withheld: it may quote a secret"
	}
}

// queueRuns inserts the River jobs of the runs, in the transaction that
// created or released them.
func (s *Scheduler) queueRuns(ctx context.Context, tx pgx.Tx, runIDs []uuid.UUID) error {
	if len(runIDs) == 0 {
		return nil
	}
	params := make([]river.InsertManyParams, len(runIDs))
	for i, id := range runIDs {
		params[i] = river.InsertManyParams{Args: jobs.RunArgs{RunID: id}}
	}
	if _, err := s.queue.InsertManyTx(ctx, tx, params); err != nil {
		return fmt.Errorf("queue %d runs: %w", len(runIDs), err)
	}
	return nil
}
