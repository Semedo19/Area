package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"area/server/internal/jobs"
)

const (
	// stopTimeout is how long the runs in progress may take to finish once
	// the worker is asked to stop. It stays under the stop_grace_period of the
	// worker in compose.yaml (10 s), after which Docker kills it. A run still going is then cancelled, and
	// River takes it back later (ADR 0010).
	stopTimeout = 8 * time.Second
	// cancelTimeout bounds the wait for the cancelled runs to return.
	cancelTimeout = time.Second
	// waitForExecutor is how long a run job waits before the worker takes it
	// again, while no executor exists.
	waitForExecutor = 5 * time.Minute
)

// Job is one try of a run job.
type Job struct {
	RunID uuid.UUID
	// Last is set on the last try of the budget (jobs.MaxAttempts): a
	// temporary failure then sends the run to the dead letter (ADR 0013).
	Last bool
}

// Executor executes one try of a workflow run. An error makes River try the
// job again later; river.JobCancel ends it without another try.
type Executor func(ctx context.Context, job Job) error

// runWorker hands each run job to its executor.
type runWorker struct {
	river.WorkerDefaults[jobs.RunArgs]
	execute Executor
}

func (w *runWorker) Work(ctx context.Context, job *river.Job[jobs.RunArgs]) error {
	return w.execute(ctx, Job{RunID: job.Args.RunID, Last: job.Attempt >= job.MaxAttempts})
}

// Workers returns the jobs that the worker executes, each with its code.
func Workers(execute Executor) *river.Workers {
	workers := river.NewWorkers()
	river.AddWorker(workers, &runWorker{execute: execute})
	return workers
}

// MissingExecutor stands in for the run executor (NewExecutor) until the
// worker can reach the connectors service (#205). It snoozes each job: River
// takes it again after waitForExecutor, without counting an attempt, so that
// no run is lost (ENG-ASYNC) and the waiting runs go as soon as the executor
// is wired. It logs each run left waiting.
func MissingExecutor(logger *slog.Logger) Executor {
	return func(_ context.Context, job Job) error {
		logger.Warn("run waiting: no executor yet", slog.String("run_id", job.RunID.String()),
			slog.String("retry_in", waitForExecutor.String()))
		return river.JobSnooze(waitForExecutor)
	}
}

// Run executes the run jobs of the queue, at most maxRuns at a time, until ctx
// is cancelled. It then stops taking jobs and lets the runs in progress
// finish (stopTimeout), before cancelling the ones still going.
func Run(ctx context.Context, pool *pgxpool.Pool, maxRuns int, execute Executor, logger *slog.Logger) error {
	client, err := river.NewClient(riverpgxv5.New(pool), RiverConfig(Workers(execute), maxRuns, logger))
	if err != nil {
		return fmt.Errorf("create the River client: %w", err)
	}
	// Cancelling the context given to Start stops River at once, cutting the
	// runs in progress: the stop goes through Stop instead.
	if err := client.Start(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("start River: %w", err)
	}
	logger.Info("worker started", slog.Int("max_runs", maxRuns))

	<-ctx.Done()
	logger.Info("worker stopping: waiting for the runs in progress", slog.String("timeout", stopTimeout.String()))
	return stop(client, logger)
}

func stop(client *river.Client[pgx.Tx], logger *slog.Logger) error {
	stopCtx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	if err := client.Stop(stopCtx); err == nil {
		logger.Info("worker stopped")
		return nil
	}

	logger.Warn("runs still in progress after the timeout: cancelling them", slog.String("timeout", stopTimeout.String()))
	cancelCtx, cancelCancel := context.WithTimeout(context.Background(), cancelTimeout)
	defer cancelCancel()
	if err := client.StopAndCancel(cancelCtx); err != nil {
		return fmt.Errorf("stop River: %w", err)
	}
	return nil
}
