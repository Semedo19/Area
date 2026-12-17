package database

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// These tests check the run table of 00013 (ADR 0010, ADR 0013): a run of a
// workflow for an occurrence, with the data of its trigger.

// runRows are the rows behind a run: its workflow, watch and occurrence.
type runRows struct {
	subscription, watch, occurrence, workflow, run string
}

// insertRun creates a workflow and a queued run of a new occurrence.
func insertRun(t *testing.T, ctx context.Context, conn *pgx.Conn) runRows {
	t.Helper()
	var r runRows
	var err error
	if r.workflow, err = insertWorkflow(ctx, conn, mvpWorkflow()); err != nil {
		t.Fatal(err)
	}
	r.subscription, r.watch = insertWatch(t, ctx, conn)
	r.occurrence = insertOccurrence(t, ctx, conn, r.watch)
	err = conn.QueryRow(ctx, `INSERT INTO run (workflow_id, occurrence_id, status, trigger_type, trigger_outputs, occurred_at)
		VALUES ($1, $2, 'queued', 'github.issue_opened', '{"title": "x"}', now()) RETURNING id`,
		r.workflow, r.occurrence).Scan(&r.run)
	if err != nil {
		t.Fatalf("insert a run: %v", err)
	}
	return r
}

func TestRunSchemaRejectsInvalidRows(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	r := insertRun(t, ctx, conn)

	const insert = `INSERT INTO run (workflow_id, occurrence_id, status, trigger_type, trigger_outputs, occurred_at, finished_at)
		VALUES ($1, $2, $3, $4, $5, now(), $6)`
	expectViolations(t, ctx, conn, []violation{
		{"a second run of the same occurrence", insert,
			[]any{r.workflow, r.occurrence, "queued", "github.issue_opened", "{}", nil}, "run_workflow_id_occurrence_id_key"},
		{"an unknown status", insert,
			[]any{r.workflow, nil, "paused", "github.issue_opened", "{}", nil}, "run_status_check"},
		{"a run over without end date", insert,
			[]any{r.workflow, nil, "succeeded", "github.issue_opened", "{}", nil}, "finished_when_over"},
		{"a run in progress with an end date", insert,
			[]any{r.workflow, nil, "running", "github.issue_opened", "{}", "2026-12-01T00:00:00Z"}, "finished_when_over"},
		{"a malformed trigger type", insert,
			[]any{r.workflow, nil, "queued", "GitHub", "{}", nil}, "run_trigger_type_check"},
		{"trigger outputs that are not an object", insert,
			[]any{r.workflow, nil, "queued", "github.issue_opened", `"x"`, nil}, "run_trigger_outputs_check"},
		{"a run of a missing workflow", insert,
			[]any{missingID, nil, "queued", "github.issue_opened", "{}", nil}, "run_workflow_id_fkey"},
	})
}

// TestRunSchemaAcceptsRunsWithoutOccurrence shows that runs whose occurrence
// was purged do not collide: PostgreSQL holds NULLs distinct.
func TestRunSchemaAcceptsRunsWithoutOccurrence(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	r := insertRun(t, ctx, conn)
	for range 2 {
		_, err := conn.Exec(ctx, `INSERT INTO run (workflow_id, status, trigger_type, occurred_at, finished_at)
			VALUES ($1, 'failed', 'github.issue_opened', now(), now())`, r.workflow)
		if err != nil {
			t.Fatalf("run without occurrence: %v", err)
		}
	}
}

func TestRunSchemaCascades(t *testing.T) {
	t.Run("a purged occurrence leaves its run", func(t *testing.T) {
		ctx, _, conn := migratedSchema(t)
		r := insertRun(t, ctx, conn)
		if _, err := conn.Exec(ctx, "DELETE FROM occurrence WHERE id = $1", r.occurrence); err != nil {
			t.Fatal(err)
		}
		if !rowExists(ctx, conn, "SELECT true FROM run WHERE id = $1 AND occurrence_id IS NULL", r.run) {
			t.Fatal("the run is gone, or still points to the purged occurrence")
		}
	})

	t.Run("a deleted subscription leaves the runs", func(t *testing.T) {
		ctx, _, conn := migratedSchema(t)
		r := insertRun(t, ctx, conn)
		if _, err := conn.Exec(ctx, "DELETE FROM subscription WHERE id = $1", r.subscription); err != nil {
			t.Fatal(err)
		}
		if !rowExists(ctx, conn, "SELECT true FROM run WHERE id = $1 AND occurrence_id IS NULL", r.run) {
			t.Fatal("the run did not outlive the subscription of its trigger")
		}
	})

	t.Run("a deleted workflow takes its runs", func(t *testing.T) {
		ctx, _, conn := migratedSchema(t)
		r := insertRun(t, ctx, conn)
		if _, err := conn.Exec(ctx, "DELETE FROM workflow WHERE id = $1", r.workflow); err != nil {
			t.Fatal(err)
		}
		if rowExists(ctx, conn, "SELECT true FROM run WHERE id = $1", r.run) {
			t.Fatal("the run outlived its workflow")
		}
	})
}

func TestRunSchemaGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	// ADR 0010: the API reads the history, the scheduler creates the runs,
	// the worker reads them.
	expectTableGrants(t, ctx, conn, "run", map[string][]string{
		"area_api":       {"SELECT"},
		"area_scheduler": {"SELECT", "INSERT"},
		"area_worker":    {"SELECT"},
	})

	// The scheduler and the worker change the status of a run, and nothing
	// else in it.
	for _, role := range []string{"area_scheduler", "area_worker", "area_api", "area_connectors"} {
		for _, column := range []string{"status", "finished_at", "trigger_outputs", "workflow_id", "occurrence_id"} {
			var got bool
			err := conn.QueryRow(ctx, "SELECT has_column_privilege($1, 'run', $2, 'UPDATE')", role, column).Scan(&got)
			if err != nil {
				t.Fatalf("has_column_privilege(%s, %s): %v", role, column, err)
			}
			expected := (role == "area_scheduler" || role == "area_worker") && (column == "status" || column == "finished_at")
			if got != expected {
				t.Errorf("%s UPDATE on run.%s: got %t, want %t", role, column, got, expected)
			}
		}
	}
}

// TestRunSchemaIndexesTheHeldRuns: the scheduler reads the held runs at
// every cycle, through a partial index that skips the history.
func TestRunSchemaIndexesTheHeldRuns(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	var definition string
	err := conn.QueryRow(ctx, "SELECT indexdef FROM pg_indexes WHERE indexname = 'run_held_idx'").Scan(&definition)
	if err != nil {
		t.Fatalf("read run_held_idx: %v", err)
	}
	if !strings.Contains(definition, "(occurred_at)") || !strings.Contains(definition, "WHERE (status = 'held'::text)") {
		t.Fatalf("run_held_idx is %q, want a partial index of the held runs on occurred_at", definition)
	}
}

// TestRunSchemaIndexesTheHistory: the history of the runs (#73) reads them
// the latest first, from the (created_at, id) of the last run of a page.
func TestRunSchemaIndexesTheHistory(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	var definition string
	err := conn.QueryRow(ctx, "SELECT indexdef FROM pg_indexes WHERE indexname = 'run_history_idx'").Scan(&definition)
	if err != nil {
		t.Fatalf("read run_history_idx: %v", err)
	}
	if !strings.Contains(definition, "(workflow_id, created_at DESC, id DESC)") {
		t.Fatalf("run_history_idx is %q, want an index of the runs of a workflow, the latest first", definition)
	}
}
