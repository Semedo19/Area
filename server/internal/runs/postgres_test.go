package runs_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"area/server/internal/database"
	"area/server/internal/runs"
	"area/server/migrations"
)

// These tests need a real PostgreSQL, with the URLs of internal/database:
// they are skipped when one is unset. The store runs as area_api, so that
// they also check its grants. The runs are written as the migrator, in place
// of the scheduler and the worker.
const (
	envMigratorURL = "TEST_DATABASE_URL"
	envAPIURL      = "TEST_API_DATABASE_URL"
)

// The criterion of #73: the history of a user holds only the runs of their
// workflows, the latest first.
func TestPostgresStoreListsTheRunsOfTheUserTheLatestFirst(t *testing.T) {
	ctx, store, db := postgresStore(t)
	flow := db.workflow(alice, "Bugs")
	other := db.workflow(alice, "Other")
	theirs := db.workflow(bob, "Theirs")
	oldest := db.run(flow, start, "succeeded")
	middle := db.run(other, start.Add(time.Second), "failed")
	latest := db.run(flow, start.Add(2*time.Second), "queued")
	db.run(theirs, start.Add(3*time.Second), "succeeded")

	list, err := store.List(ctx, alice, runs.Filter{}, nil, 10)

	if err != nil || !slices.Equal(ids(list), []uuid.UUID{latest, middle, oldest}) {
		t.Fatalf("List() = %v, %v, want alice's runs %v, the latest first", ids(list), err, []uuid.UUID{latest, middle, oldest})
	}
	want := runs.Summary{ID: middle, WorkflowID: other, WorkflowName: "Other", Status: "failed", CreatedAt: start.Add(time.Second)}
	finished := start.Add(time.Second + time.Minute)
	want.FinishedAt = &finished
	if got := list[1]; !sameSummary(got, want) {
		t.Fatalf("List()[1] = %+v, want %+v", got, want)
	}
	if list[0].FinishedAt != nil {
		t.Fatalf("a queued run has finished_at %v, want none", list[0].FinishedAt)
	}
}

func TestPostgresStoreFiltersByWorkflowAndStatus(t *testing.T) {
	ctx, store, db := postgresStore(t)
	flow := db.workflow(alice, "Bugs")
	other := db.workflow(alice, "Other")
	failed := db.run(flow, start, "failed")
	db.run(flow, start.Add(time.Second), "succeeded")
	db.run(other, start.Add(2*time.Second), "failed")
	status := "failed"

	byWorkflow, err := store.List(ctx, alice, runs.Filter{WorkflowID: &flow}, nil, 10)
	if err != nil || len(byWorkflow) != 2 {
		t.Fatalf("List(workflow) = %v, %v, want the 2 runs of the workflow", ids(byWorkflow), err)
	}
	both, err := store.List(ctx, alice, runs.Filter{WorkflowID: &flow, Status: &status}, nil, 10)
	if err != nil || !slices.Equal(ids(both), []uuid.UUID{failed}) {
		t.Fatalf("List(workflow, failed) = %v, %v, want %v", ids(both), err, failed)
	}
	theirs, err := store.List(ctx, bob, runs.Filter{WorkflowID: &flow}, nil, 10)
	if err != nil || len(theirs) != 0 {
		t.Fatalf("List() of bob on alice's workflow = %v, %v, want none", ids(theirs), err)
	}
}

// The scheduler creates the runs of a cycle in one transaction: they share
// created_at, and id orders them, without losing nor repeating one between
// pages.
func TestPostgresStorePagesThroughRunsCreatedTogether(t *testing.T) {
	ctx, store, db := postgresStore(t)
	flow := db.workflow(alice, "Bugs")
	var all []uuid.UUID
	for range 5 {
		all = append(all, db.run(flow, start, "succeeded"))
	}
	all = append(all, db.run(flow, start.Add(-time.Second), "succeeded"))

	var got []uuid.UUID
	var after *runs.Position
	for range len(all) {
		page, err := store.List(ctx, alice, runs.Filter{WorkflowID: &flow}, after, 2)
		if err != nil {
			t.Fatalf("List(): %v", err)
		}
		if len(page) == 0 {
			break
		}
		got = append(got, ids(page)...)
		last := page[len(page)-1]
		after = &runs.Position{CreatedAt: last.CreatedAt, ID: last.ID}
	}

	if len(got) != len(all) {
		t.Fatalf("pages hold %d runs, want %d: %v", len(got), len(all), got)
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range got {
		if seen[id] {
			t.Fatalf("run %v shows twice in %v", id, got)
		}
		seen[id] = true
	}
	if got[len(got)-1] != all[len(all)-1] {
		t.Fatalf("last run = %v, want the oldest %v", got[len(got)-1], all[len(all)-1])
	}
}

// The cursor goes through the database and back: the microseconds of
// created_at survive it.
func TestPostgresStoreContinuesFromACursor(t *testing.T) {
	ctx, store, db := postgresStore(t)
	flow := db.workflow(alice, "Bugs")
	oldest := db.run(flow, start.Add(123456*time.Microsecond), "succeeded")
	db.run(flow, start.Add(time.Second+654321*time.Microsecond), "succeeded")
	service := runs.NewService(store)

	first, err := service.List(ctx, alice, runs.Filter{}, "", 1)
	if err != nil || first.NextCursor == "" {
		t.Fatalf("first page = %+v, %v, want a next cursor", first, err)
	}
	second, err := service.List(ctx, alice, runs.Filter{}, first.NextCursor, 1)

	if err != nil || !slices.Equal(ids(second.Items), []uuid.UUID{oldest}) || second.NextCursor != "" {
		t.Fatalf("second page = %v, cursor %q, %v, want only %v and no next page", ids(second.Items), second.NextCursor, err, oldest)
	}
}

func TestPostgresStoreReadsARunWithItsSteps(t *testing.T) {
	ctx, store, db := postgresStore(t)
	flow := db.workflow(alice, "Bugs")
	id := db.run(flow, start, "failed")
	db.exec(`UPDATE run SET trigger_outputs = '{"title": "Crash", "labels": ["bug"]}' WHERE id = $1`, id)
	// Written out of order: the steps come back by seq.
	db.exec(`INSERT INTO run_step (run_id, node_id, seq, kind, node_type, status, attempts, started_at, finished_at,
		error_code, error_message) VALUES ($1, 'node_3', 3, 'reaction', 'chat.post', 'failed', 2, $2, $3,
		'rate_limited', 'too many requests')`, id, start.Add(3*time.Second), start.Add(4*time.Second))
	db.exec(`INSERT INTO run_step (run_id, node_id, seq, kind, node_type, status, attempts, started_at, finished_at,
		outputs, missing_values) VALUES ($1, 'node_1', 1, 'reaction', 'notes.write', 'succeeded', 1, $2, $3,
		'{"note_id": "n-1"}', '{trigger.body}')`, id, start.Add(time.Second), start.Add(2*time.Second))
	db.exec(`INSERT INTO run_step (run_id, node_id, seq, kind, status, attempts, started_at, finished_at, branch,
		left_missing) VALUES ($1, 'node_2', 2, 'condition', 'succeeded', 1, $2, $2, 'then', false)`,
		id, start.Add(2*time.Second))

	got, err := store.Get(ctx, alice, id)
	if err != nil {
		t.Fatalf("Get(): %v", err)
	}

	if got.ID != id || got.WorkflowID != flow || got.WorkflowName != "Bugs" || got.Status != "failed" ||
		got.TriggerType != "chat.mentioned" || got.FinishedAt == nil {
		t.Fatalf("Get() = %+v, want the failed run of Bugs, started by chat.mentioned", got.Summary)
	}
	if want := map[string]any{"title": "Crash", "labels": []any{"bug"}}; !reflect.DeepEqual(got.TriggerOutputs, want) {
		t.Fatalf("TriggerOutputs = %v, want %v", got.TriggerOutputs, want)
	}
	if len(got.Steps) != 3 {
		t.Fatalf("Steps = %+v, want 3", got.Steps)
	}
	reaction, condition, failed := got.Steps[0], got.Steps[1], got.Steps[2]
	if reaction.NodeID != "node_1" || reaction.Kind != "reaction" || *reaction.NodeType != "notes.write" ||
		reaction.Status != "succeeded" || reaction.Attempts != 1 || !reaction.StartedAt.Equal(start.Add(time.Second)) ||
		!reflect.DeepEqual(reaction.Outputs, map[string]any{"note_id": "n-1"}) ||
		!slices.Equal(reaction.MissingValues, []string{"trigger.body"}) || reaction.Error != nil || reaction.Branch != nil {
		t.Fatalf("Steps[0] = %+v, want the reaction node_1 that succeeded", reaction)
	}
	if condition.NodeID != "node_2" || condition.Kind != "condition" || condition.NodeType != nil ||
		condition.Branch == nil || *condition.Branch != "then" || condition.LeftMissing == nil || *condition.LeftMissing ||
		condition.Outputs != nil || len(condition.MissingValues) != 0 {
		t.Fatalf("Steps[1] = %+v, want the condition node_2 that took then", condition)
	}
	if failed.NodeID != "node_3" || failed.Status != "failed" || failed.Attempts != 2 || failed.Outputs != nil ||
		failed.Error == nil || *failed.Error != (runs.StepError{Code: "rate_limited", Message: "too many requests"}) {
		t.Fatalf("Steps[2] = %+v, want the reaction node_3 that failed with rate_limited", failed)
	}
}

func TestPostgresStoreReadsASkippedStepWithoutDates(t *testing.T) {
	ctx, store, db := postgresStore(t)
	id := db.run(db.workflow(alice, "Bugs"), start, "failed")
	db.exec(`INSERT INTO run_step (run_id, node_id, seq, kind, node_type, status, attempts)
		VALUES ($1, 'node_1', 1, 'reaction', 'chat.post', 'skipped', 0)`, id)

	got, err := store.Get(ctx, alice, id)

	if err != nil || len(got.Steps) != 1 {
		t.Fatalf("Get() = %+v, %v, want the skipped step", got, err)
	}
	if s := got.Steps[0]; s.Status != "skipped" || s.Attempts != 0 || s.StartedAt != nil || s.FinishedAt != nil {
		t.Fatalf("Steps[0] = %+v, want a skipped step, never tried, without dates", s)
	}
}

func TestPostgresStoreReadsARunWithoutSteps(t *testing.T) {
	ctx, store, db := postgresStore(t)
	id := db.run(db.workflow(alice, "Bugs"), start, "queued")

	got, err := store.Get(ctx, alice, id)

	if err != nil || got.Steps == nil || len(got.Steps) != 0 || got.FinishedAt != nil {
		t.Fatalf("Get() = %+v, %v, want a queued run with an empty list of steps", got, err)
	}
	if got.TriggerOutputs == nil {
		t.Fatalf("TriggerOutputs = nil, want the empty object of the schema")
	}
}

func TestPostgresStoreHidesTheRunsOfOtherUsers(t *testing.T) {
	ctx, store, db := postgresStore(t)
	theirs := db.run(db.workflow(bob, "Theirs"), start, "succeeded")

	for name, id := range map[string]uuid.UUID{"another user's run": theirs, "no run": uuid.New()} {
		t.Run(name, func(t *testing.T) {
			if _, err := store.Get(ctx, alice, id); !errors.Is(err, runs.ErrNotFound) {
				t.Fatalf("Get() = %v, want ErrNotFound", err)
			}
		})
	}
}

// sameSummary compares two summaries, their dates as instants.
func sameSummary(a, b runs.Summary) bool {
	sameEnd := (a.FinishedAt == nil) == (b.FinishedAt == nil) && (a.FinishedAt == nil || a.FinishedAt.Equal(*b.FinishedAt))
	return a.ID == b.ID && a.WorkflowID == b.WorkflowID && a.WorkflowName == b.WorkflowName && a.Status == b.Status &&
		a.CreatedAt.Equal(b.CreatedAt) && sameEnd
}

// fixtures writes, as the migrator, what the scheduler and the worker would.
type fixtures struct {
	t   *testing.T
	ctx context.Context
	db  *pgx.Conn
}

func (f fixtures) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(f.ctx, sql, args...); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

// workflow creates a workflow of userID, without nodes: the history does not
// read them.
func (f fixtures) workflow(userID uuid.UUID, name string) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	if err := f.db.QueryRow(f.ctx, `INSERT INTO workflow (user_id, name) VALUES ($1, $2) RETURNING id`, userID, name).Scan(&id); err != nil {
		f.t.Fatalf("create workflow: %v", err)
	}
	return id
}

// run creates a run of workflowID, created at createdAt, in status. A run
// over ends a minute after it was created.
func (f fixtures) run(workflowID uuid.UUID, createdAt time.Time, status string) uuid.UUID {
	f.t.Helper()
	var finishedAt *time.Time
	if status == "succeeded" || status == "failed" || status == "ignored" {
		end := createdAt.Add(time.Minute)
		finishedAt = &end
	}
	var id uuid.UUID
	err := f.db.QueryRow(f.ctx, `INSERT INTO run (workflow_id, status, trigger_type, occurred_at, created_at, finished_at)
		VALUES ($1, $2, 'chat.mentioned', $3, $3, $4) RETURNING id`, workflowID, status, createdAt, finishedAt).Scan(&id)
	if err != nil {
		f.t.Fatalf("create run: %v", err)
	}
	return id
}

// postgresStore returns a store on a fresh schema of the test database, as
// area_api, with the accounts alice and bob, and the fixtures to fill it.
func postgresStore(t *testing.T) (context.Context, *runs.PostgresStore, fixtures) {
	t.Helper()
	migratorConfig := connConfigFromEnv(t, envMigratorURL)
	apiConfig := connConfigFromEnv(t, envAPIURL)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)

	schema := pgx.Identifier{fmt.Sprintf("test_runs_%d", time.Now().UnixNano())}.Sanitize()
	migrator := connect(t, ctx, migratorConfig)
	for _, sql := range []string{"CREATE SCHEMA " + schema, "GRANT USAGE ON SCHEMA " + schema + " TO area_api"} {
		if _, err := migrator.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		if _, err := migrator.Exec(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop schema: %v", err)
		}
	})

	migratorConfig.RuntimeParams["search_path"] = schema
	if _, err := database.Migrate(ctx, migratorConfig, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	f := fixtures{t: t, ctx: ctx, db: migrator}
	f.exec("SET search_path TO " + schema)
	for _, id := range []uuid.UUID{alice, bob} {
		f.exec("INSERT INTO user_account (id, email) VALUES ($1, $2)", id, id.String()+"@example.com")
	}
	apiConfig.RuntimeParams["search_path"] = schema
	return ctx, runs.NewPostgresStore(connect(t, ctx, apiConfig)), f
}

func connConfigFromEnv(t *testing.T, key string) *pgx.ConnConfig {
	t.Helper()
	url := os.Getenv(key)
	if url == "" {
		t.Skipf("%s is unset: no database to test against", key)
	}
	connConfig, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse %s: %v", key, err)
	}
	return connConfig
}

func connect(t *testing.T, ctx context.Context, connConfig *pgx.ConnConfig) *pgx.Conn {
	t.Helper()
	conn, err := pgx.ConnectConfig(ctx, connConfig)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}
