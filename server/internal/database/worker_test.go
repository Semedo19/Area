package database

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"area/server/internal/jobs"
	"area/server/internal/worker"
)

// These tests run worker.Run, the loop of cmd/worker, as area_worker, on run
// jobs queued as area_scheduler (ENG-ASYNC, ADR 0010).

// gauge counts the runs in progress, and keeps the highest count seen.
type gauge struct {
	mu                  sync.Mutex
	running, peak, done int
}

func (g *gauge) enter() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.running++
	g.peak = max(g.peak, g.running)
}

func (g *gauge) leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.running--
	g.done++
}

func (g *gauge) read() (running, peak, done int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.running, g.peak, g.done
}

func TestWorkerRunsAtMostMaxRunsAtOnce(t *testing.T) {
	for _, maxRuns := range []int{1, 3} {
		t.Run("WORKER_MAX_RUNS="+strconv.Itoa(maxRuns), func(t *testing.T) {
			ctx, scheduler, workerPool, _ := workerSetup(t)
			total := 2*maxRuns + 1
			queueRuns(t, ctx, scheduler, total)

			var g gauge
			release := make(chan struct{})
			execute := func(ctx context.Context, _ worker.Job) error {
				g.enter()
				defer g.leave()
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			stopWorker := startWorker(t, ctx, workerPool, maxRuns, execute, slog.New(slog.DiscardHandler))

			waitFor(t, 30*time.Second, "the worker to take its first runs", func() bool {
				running, _, _ := g.read()
				return running >= maxRuns
			})
			// Longer than River's fetch interval (1 s): a worker allowed
			// more runs would have taken them by now.
			time.Sleep(2 * time.Second)
			if _, peak, _ := g.read(); peak != maxRuns {
				t.Fatalf("%d runs at once, want %d", peak, maxRuns)
			}

			close(release)
			waitFor(t, 30*time.Second, "every run to finish", func() bool {
				_, _, done := g.read()
				return done == total
			})
			if _, peak, _ := g.read(); peak != maxRuns {
				t.Fatalf("%d runs at once, want %d", peak, maxRuns)
			}
			stopWorker()
		})
	}
}

func TestWorkerLetsRunsInProgressFinishOnStop(t *testing.T) {
	ctx, scheduler, workerPool, migrator := workerSetup(t)
	ids := queueRuns(t, ctx, scheduler, 1)

	started := make(chan struct{})
	// The run ends early, with an error, if the stop cancels it.
	execute := func(ctx context.Context, _ worker.Job) error {
		close(started)
		select {
		case <-time.After(time.Second):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	stopWorker := startWorker(t, ctx, workerPool, 1, execute, slog.New(slog.DiscardHandler))

	select {
	case <-started:
	case <-time.After(30 * time.Second):
		t.Fatal("the run did not start within 30 s")
	}
	stopWorker()

	var state string
	if err := migrator.QueryRow(ctx, "SELECT state FROM river_job WHERE id = $1", ids[0]).Scan(&state); err != nil {
		t.Fatalf("read the job: %v", err)
	}
	if state != "completed" {
		t.Fatalf("job %s after the stop, want completed", state)
	}
}

// TestWorkerExecutesTheQueuedRuns: a run queued as the scheduler does goes
// through River to the run executor, and ends recorded (#48).
func TestWorkerExecutesTheQueuedRuns(t *testing.T) {
	ctx, scheduler, workerPool, migrator := workerSetup(t)
	workflowID, err := insertWorkflow(ctx, migrator, []node{trigger(), reaction("node_1", "main", 1)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Exec(ctx, `UPDATE workflow_node SET params = '{"channel": "news", "text": "{{ trigger.title }}"}'
		WHERE workflow_id = $1 AND node_id = 'node_1'`, workflowID); err != nil {
		t.Fatal(err)
	}
	var runID uuid.UUID
	if err := migrator.QueryRow(ctx, `INSERT INTO run (workflow_id, status, trigger_type, trigger_outputs, occurred_at)
		VALUES ($1, 'queued', 'github.issue_opened', '{"title": "Crash", "labels": [], "opened_at": "2026-12-11T10:00:00Z"}', now())
		RETURNING id`, workflowID).Scan(&runID); err != nil {
		t.Fatalf("insert a run: %v", err)
	}
	if _, err := insertOnlyClient(t, scheduler).Insert(ctx, jobs.RunArgs{RunID: runID}, nil); err != nil {
		t.Fatalf("queue the run: %v", err)
	}

	reactor := &fakeReactor{fail: map[string][]error{}}
	logger := slog.New(slog.DiscardHandler)
	execute := worker.NewExecutor(workerPool, executorRegistry(t), reactor.react, logger)
	stopWorker := startWorker(t, ctx, workerPool, 1, execute, logger)

	waitFor(t, 30*time.Second, "the run to succeed", func() bool {
		return rowExists(ctx, migrator, "SELECT true FROM run WHERE id = $1 AND status = 'succeeded'", runID)
	})
	stopWorker()
	if got := reactor.channels(); len(got) != 1 || got[0] != "news" {
		t.Fatalf("reactions executed in %v, want [news]", got)
	}
}

// workerSetup migrates a test schema and returns pools connected as
// area_scheduler, which queues runs, and area_worker, plus the migrator
// connection.
func workerSetup(t *testing.T) (context.Context, *pgxpool.Pool, *pgxpool.Pool, *pgx.Conn) {
	t.Helper()
	ctx, migratorConfig, migrator := migratedSchema(t)
	scheduler := rolePool(t, ctx, migrator, migratorConfig, envSchedulerURL, "area_scheduler")
	workerPool := rolePool(t, ctx, migrator, migratorConfig, envWorkerURL, "area_worker")
	return ctx, scheduler, workerPool, migrator
}

// queueRuns inserts n run jobs as the scheduler does, and returns their ids.
func queueRuns(t *testing.T, ctx context.Context, scheduler *pgxpool.Pool, n int) []int64 {
	t.Helper()
	client := insertOnlyClient(t, scheduler)
	ids := make([]int64, n)
	for i := range ids {
		job, err := client.Insert(ctx, jobs.RunArgs{RunID: uuid.New()}, nil)
		if err != nil {
			t.Fatalf("queue a run: %v", err)
		}
		ids[i] = job.Job.ID
	}
	return ids
}

// startWorker runs worker.Run in the background and returns the function
// that stops it as docker stop does, then checks that it returned no error.
// The worker is also stopped at the end of the test.
func startWorker(t *testing.T, ctx context.Context, pool *pgxpool.Pool, maxRuns int, execute worker.Executor, logger *slog.Logger) func() {
	t.Helper()
	runCtx, cancel := context.WithCancel(ctx)
	returned := make(chan error, 1)
	go func() { returned <- worker.Run(runCtx, pool, maxRuns, execute, logger) }()

	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			select {
			case err := <-returned:
				if err != nil {
					t.Errorf("worker.Run: %v", err)
				}
			case <-time.After(15 * time.Second):
				t.Error("the worker did not stop within 15 s")
			}
		})
	}
	t.Cleanup(stop)
	return stop
}
