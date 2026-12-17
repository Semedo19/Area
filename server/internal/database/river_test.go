package database

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"area/server/internal/worker"
)

// These tests run a real River client against the migrations of
// server/migrations, with the role of each service instead of a superuser.
// They check that the grants of the River tables (ADR 0010, corrected by
// ADR 0017) are enough for what each service does with the queue, and no
// more than that.

// probeArgs is the job of these tests. A real job only carries a run id
// (ADR 0010).
type probeArgs struct {
	RunID string `json:"run_id"`
}

func (probeArgs) Kind() string { return "probe" }

type probeWorker struct {
	river.WorkerDefaults[probeArgs]
}

func (probeWorker) Work(context.Context, *river.Job[probeArgs]) error { return nil }

// periodicArgs stands for the periodic job that takes back the runs lost by
// a worker (ADR 0013): the leader inserts it, with the worker's role.
type periodicArgs struct{}

func (periodicArgs) Kind() string { return "periodic" }

type periodicWorker struct {
	river.WorkerDefaults[periodicArgs]
}

func (periodicWorker) Work(context.Context, *river.Job[periodicArgs]) error { return nil }

func TestRiverSchemaGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	all := []string{"SELECT", "INSERT", "UPDATE", "DELETE"}
	// Inserting a job returns the row. The UPDATE of a unique job already
	// there is a column privilege, checked below.
	insert := []string{"SELECT", "INSERT"}
	// Rights of each service role on whole tables. A table or a privilege
	// left out must be refused. river_notification is only used by River
	// under SQLite.
	want := map[string]map[string][]string{
		// The API reads the lease of the leader for GET /health (ADR 0026).
		"area_api":        {"river_job": insert, "river_leader": {"SELECT"}},
		"area_scheduler":  {"river_job": insert},
		"area_worker":     {"river_job": all, "river_leader": all, "river_queue": all},
		"area_connectors": {},
	}
	tables := []string{"river_job", "river_leader", "river_queue", "river_notification"}
	for role, granted := range want {
		for _, table := range tables {
			for _, privilege := range append(all, "TRUNCATE") {
				var got bool
				err := conn.QueryRow(ctx, "SELECT has_table_privilege($1, $2, $3)",
					role, table, privilege).Scan(&got)
				if err != nil {
					t.Fatalf("has_table_privilege(%s, %s, %s): %v", role, table, privilege, err)
				}
				if expected := slices.Contains(granted[table], privilege); got != expected {
					t.Errorf("%s %s on %s: got %t, want %t", role, privilege, table, got, expected)
				}
			}
		}
	}

	// UPDATE on the columns of river_job: the roles that only insert jobs
	// may update kind, which River's ON CONFLICT … DO UPDATE sets, and no
	// other column, so that they cannot change the state of a job.
	rows, err := conn.Query(ctx, `SELECT attname FROM pg_attribute
		WHERE attrelid = 'river_job'::regclass AND attnum > 0 AND NOT attisdropped`)
	if err != nil {
		t.Fatalf("list the columns of river_job: %v", err)
	}
	columns, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("list the columns of river_job: %v", err)
	}
	wantUpdate := map[string]func(column string) bool{
		"area_api":        func(column string) bool { return column == "kind" },
		"area_scheduler":  func(column string) bool { return column == "kind" },
		"area_worker":     func(string) bool { return true },
		"area_connectors": func(string) bool { return false },
	}
	for role, updates := range wantUpdate {
		for _, column := range columns {
			var got bool
			err := conn.QueryRow(ctx, "SELECT has_column_privilege($1, 'river_job', $2, 'UPDATE')",
				role, column).Scan(&got)
			if err != nil {
				t.Fatalf("has_column_privilege(%s, river_job, %s): %v", role, column, err)
			}
			if expected := updates(column); got != expected {
				t.Errorf("%s UPDATE on river_job.%s: got %t, want %t", role, column, got, expected)
			}
		}
	}

	// The id sequences: river_job uses a bigserial, so every role that
	// inserts jobs needs it.
	wantSequence := map[string]map[string]bool{
		"river_job_id_seq":          {"area_api": true, "area_scheduler": true, "area_worker": true},
		"river_notification_id_seq": {},
	}
	for sequence, roles := range wantSequence {
		for _, role := range []string{"area_api", "area_scheduler", "area_worker", "area_connectors"} {
			var got bool
			err := conn.QueryRow(ctx, "SELECT has_sequence_privilege($1, $2, 'USAGE')", role, sequence).Scan(&got)
			if err != nil {
				t.Fatalf("has_sequence_privilege(%s, %s): %v", role, sequence, err)
			}
			if got != roles[role] {
				t.Errorf("%s USAGE on %s: got %t, want %t", role, sequence, got, roles[role])
			}
		}
	}
}

// TestRiverInsertsAsTheServicesThatQueueWork inserts jobs as the API (replay
// of a run) and the scheduler (new runs), inside a transaction as the
// scheduler does, then a duplicate unique job, which takes River's
// ON CONFLICT … DO UPDATE path.
func TestRiverInsertsAsTheServicesThatQueueWork(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)

	for role, env := range map[string]string{"area_api": envAPIURL, "area_scheduler": envSchedulerURL} {
		t.Run(role, func(t *testing.T) {
			pool := rolePool(t, ctx, migrator, migratorConfig, env, role)
			client := insertOnlyClient(t, pool)

			// The scheduler writes the occurrence, the run and its job in one
			// transaction (ADR 0010).
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			// Gives the connection back to the pool when an insert fails,
			// otherwise the pool waits for it forever when the test closes it.
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := client.InsertTx(ctx, tx, probeArgs{RunID: role + "-tx"}, nil); err != nil {
				t.Fatalf("insert in a transaction: %v", err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("commit: %v", err)
			}

			unique := &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
			if _, err := client.Insert(ctx, probeArgs{RunID: role + "-unique"}, unique); err != nil {
				t.Fatalf("insert a unique job: %v", err)
			}
			res, err := client.Insert(ctx, probeArgs{RunID: role + "-unique"}, unique)
			if err != nil {
				t.Fatalf("insert the same unique job again: %v", err)
			}
			if !res.UniqueSkippedAsDuplicate {
				t.Fatal("the second unique job was inserted, want it skipped as a duplicate")
			}
		})
	}
}

func TestRiverRefusesJobsFromTheConnectors(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	client := insertOnlyClient(t, rolePool(t, ctx, migrator, migratorConfig, envConnectorsURL, "area_connectors"))

	_, err := client.Insert(ctx, probeArgs{RunID: "connectors"}, nil)

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != insufficientPrivilege {
		t.Fatalf("got error %v, want PostgreSQL error %s (permission denied)", err, insufficientPrivilege)
	}
}

// TestRiverWorkerRunsTheQueueAndItsMaintenance starts a River client as
// area_worker: it is elected leader, works a job queued by the scheduler,
// inserts a periodic job, and runs River's maintenance, whose errors River
// only logs. Rows left by a past run show that each maintenance service did
// its work.
//
// The client is built with worker.RiverConfig, the configuration of
// cmd/worker, reindexer off included.
func TestRiverWorkerRunsTheQueueAndItsMaintenance(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	scheduler := insertOnlyClient(t, rolePool(t, ctx, migrator, migratorConfig, envSchedulerURL, "area_scheduler"))
	workerPool := rolePool(t, ctx, migrator, migratorConfig, envWorkerURL, "area_worker")

	job, err := scheduler.Insert(ctx, probeArgs{RunID: "worked"}, nil)
	if err != nil {
		t.Fatalf("scheduler insert: %v", err)
	}
	// Past the default retention of River: a job completed and a queue
	// unused for 2 days, and a job running for 2 hours, left by a worker
	// killed mid-run.
	var expiredJob, stuckJob int64
	err = migrator.QueryRow(ctx, `INSERT INTO river_job (state, kind, args, max_attempts, attempt, attempted_at, finalized_at)
		VALUES ('completed', 'probe', '{}', 1, 1, now() - interval '2 days', now() - interval '2 days')
		RETURNING id`).Scan(&expiredJob)
	if err != nil {
		t.Fatalf("insert an expired job: %v", err)
	}
	err = migrator.QueryRow(ctx, `INSERT INTO river_job (state, kind, args, max_attempts, attempt, attempted_at)
		VALUES ('running', 'probe', '{}', 5, 1, now() - interval '2 hours')
		RETURNING id`).Scan(&stuckJob)
	if err != nil {
		t.Fatalf("insert a stuck job: %v", err)
	}
	if _, err := migrator.Exec(ctx, `INSERT INTO river_queue (name, updated_at)
		VALUES ('expired', now() - interval '2 days')`); err != nil {
		t.Fatalf("insert an expired queue: %v", err)
	}

	logs := &recordedLogs{}
	workers := river.NewWorkers()
	river.AddWorker(workers, &probeWorker{})
	river.AddWorker(workers, &periodicWorker{})
	config := worker.RiverConfig(workers, 1, slog.New(logs))
	config.PeriodicJobs = []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return periodicArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true},
	)}
	client, err := river.NewClient(riverpgxv5.New(workerPool), config)
	if err != nil {
		t.Fatalf("new worker client: %v", err)
	}
	completed, cancelSubscription := client.Subscribe(river.EventKindJobCompleted)
	defer cancelSubscription()

	if err := client.Start(ctx); err != nil {
		t.Fatalf("start the worker: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = client.Stop(stopCtx)
	})

	// The periodic job may complete first.
	timeout := time.After(30 * time.Second)
	for worked := false; !worked; {
		select {
		case event := <-completed:
			worked = event.Job.ID == job.Job.ID
		case <-timeout:
			t.Fatal("the job was not worked within 30 s")
		}
	}

	waitFor(t, 30*time.Second, "the worker to be elected leader", func() bool {
		var leaders int
		err := migrator.QueryRow(ctx, "SELECT count(*) FROM river_leader").Scan(&leaders)
		return err == nil && leaders == 1
	})
	waitFor(t, 30*time.Second, "the leader to insert the periodic job", func() bool {
		return rowExists(ctx, migrator, "SELECT true FROM river_job WHERE kind = 'periodic'")
	})
	// The maintenance services start once the worker leads, and run at once.
	waitFor(t, 30*time.Second, "the job cleaner to delete the expired job", func() bool {
		return !rowExists(ctx, migrator, "SELECT true FROM river_job WHERE id = $1", expiredJob)
	})
	waitFor(t, 30*time.Second, "the job rescuer to take back the stuck job", func() bool {
		return !rowExists(ctx, migrator, "SELECT true FROM river_job WHERE id = $1 AND state = 'running'", stuckJob)
	})
	waitFor(t, 30*time.Second, "the queue cleaner to delete the expired queue", func() bool {
		return !rowExists(ctx, migrator, "SELECT true FROM river_queue WHERE name = 'expired'")
	})

	stopCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := client.Stop(stopCtx); err != nil {
		t.Fatalf("stop the worker: %v", err)
	}
	for _, record := range logs.atLeast(slog.LevelWarn) {
		t.Errorf("River logged %s: %s %v", record.Level, record.Message, attrs(record))
	}
}

// rolePool lets role use the test schema of migrator, and returns a pool
// connected as role to it, closed at the end of the test.
func rolePool(t *testing.T, ctx context.Context, migrator *pgx.Conn, migratorConfig *pgx.ConnConfig, env, role string) *pgxpool.Pool {
	t.Helper()
	connConfig := connConfigFromEnv(t, env)
	schema := migratorConfig.RuntimeParams["search_path"]
	if _, err := migrator.Exec(ctx, "GRANT USAGE ON SCHEMA "+schema+" TO "+pgx.Identifier{role}.Sanitize()); err != nil {
		t.Fatalf("grant usage on the test schema to %s: %v", role, err)
	}
	connConfig.RuntimeParams["search_path"] = schema

	poolConfig, err := pgxpool.ParseConfig("")
	if err != nil {
		t.Fatalf("pool config: %v", err)
	}
	poolConfig.ConnConfig = connConfig
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatalf("pool as %s: %v", role, err)
	}
	// Registered after the cleanup of isolatedSchema, so it runs before it.
	t.Cleanup(pool.Close)
	return pool
}

// insertOnlyClient is a River client that inserts jobs and works none, like
// the ones of the API and the scheduler.
func insertOnlyClient(t *testing.T, pool *pgxpool.Pool) *river.Client[pgx.Tx] {
	t.Helper()
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{})
	if err != nil {
		t.Fatalf("new insert-only client: %v", err)
	}
	return client
}

// rowExists reports whether sql returns a row. An error counts as a row, so
// that waitFor keeps waiting instead of passing on a failed query.
func rowExists(ctx context.Context, conn *pgx.Conn, sql string, args ...any) bool {
	var found bool
	err := conn.QueryRow(ctx, sql, args...).Scan(&found)
	return !errors.Is(err, pgx.ErrNoRows)
}

func waitFor(t *testing.T, timeout time.Duration, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for %s", timeout, what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// recordedLogs is a slog handler that keeps every record, so that a test
// can read what River logged.
type recordedLogs struct {
	mu      sync.Mutex
	records []slog.Record
}

func (l *recordedLogs) Enabled(context.Context, slog.Level) bool { return true }

func (l *recordedLogs) Handle(_ context.Context, record slog.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, record.Clone())
	return nil
}

// WithAttrs and WithGroup drop the attributes: the tests only read messages
// and levels.
func (l *recordedLogs) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *recordedLogs) WithGroup(string) slog.Handler      { return l }

func (l *recordedLogs) atLeast(level slog.Level) []slog.Record {
	l.mu.Lock()
	defer l.mu.Unlock()
	var found []slog.Record
	for _, r := range l.records {
		if r.Level >= level {
			found = append(found, r)
		}
	}
	return found
}

func attrs(record slog.Record) map[string]string {
	found := map[string]string{}
	record.Attrs(func(a slog.Attr) bool {
		found[a.Key] = a.Value.String()
		return true
	})
	return found
}
