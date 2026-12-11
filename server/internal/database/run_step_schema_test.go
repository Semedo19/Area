package database

import (
	"testing"
)

// These tests check the run_step table of 00015 (ADR 0013): the result of
// each node of a run, written by the run executor. When a row breaks
// several rules, PostgreSQL reports the CHECK first in alphabetical order:
// each invalid row below breaks only the rule it names.

func TestRunStepSchemaRejectsInvalidRows(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	r := insertRun(t, ctx, conn)
	_, err := conn.Exec(ctx, `INSERT INTO run_step (run_id, node_id, seq, kind, status, attempts, started_at, finished_at, branch, left_missing)
		VALUES ($1, 'node_1', 1, 'condition', 'succeeded', 1, now(), now(), 'then', false)`, r.run)
	if err != nil {
		t.Fatalf("insert a valid step: %v", err)
	}

	const insert = `INSERT INTO run_step (run_id, node_id, seq, kind, node_type, status, attempts, started_at, finished_at,
		outputs, branch, left_missing, error_code, error_message)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`
	const at, before = "2026-12-11T10:00:00Z", "2026-12-11T09:00:00Z"
	// reaction returns the args of a succeeded reaction step, with one
	// column changed.
	reaction := func(column int, value any) []any {
		args := []any{r.run, "node_2", 2, "reaction", "discord.send_message", "succeeded", 1, at, at,
			`{"message_url": "x"}`, nil, nil, nil, nil}
		args[column] = value
		return args
	}
	expectViolations(t, ctx, conn, []violation{
		{"a second step of the same node", insert, reaction(1, "node_1"), "run_step_pkey"},
		{"two steps at the same place", insert, reaction(2, 1), "run_step_run_id_seq_key"},
		{"a step of a missing run", insert, reaction(0, missingID), "run_step_run_id_fkey"},
		{"a step of the trigger", insert, reaction(1, "trigger"), "run_step_node_id_check"},
		{"a place before the first", insert, reaction(2, 0), "run_step_seq_check"},
		{"an unknown kind", insert,
			[]any{r.run, "node_2", 2, "trigger", nil, "skipped", 0, nil, nil, nil, nil, nil, nil, nil}, "run_step_kind_check"},
		{"an unknown status", insert,
			[]any{r.run, "node_2", 2, "reaction", "discord.send_message", "running", 1, at, at, nil, nil, nil, nil, nil},
			"run_step_status_check"},
		{"a malformed node type", insert, reaction(4, "Discord"), "run_step_node_type_check"},
		{"a reaction without type", insert, reaction(4, nil), "type_of_reaction_only"},
		{"negative attempts", insert, reaction(6, -1), "run_step_attempts_check"},
		{"a succeeded reaction without outputs", insert, reaction(9, nil), "outputs_of_succeeded_reaction"},
		{"outputs that are not an object", insert, reaction(9, `[]`), "run_step_outputs_check"},
		{"a step that ends before it starts", insert, reaction(8, before), "dates_in_order"},
		{"a tried step without dates", insert,
			[]any{r.run, "node_2", 2, "reaction", "discord.send_message", "succeeded", 1, nil, nil, `{}`, nil, nil, nil, nil},
			"tried_has_dates"},
		{"a succeeded step with an error", insert,
			[]any{r.run, "node_2", 2, "reaction", "discord.send_message", "succeeded", 1, at, at, `{}`, nil, nil, "timeout", "x"},
			"error_when_failed"},
		{"a failed step without error", insert,
			[]any{r.run, "node_2", 2, "reaction", "discord.send_message", "failed", 1, at, at, nil, nil, nil, nil, nil},
			"error_when_failed"},
		{"a malformed error code", insert,
			[]any{r.run, "node_2", 2, "reaction", "discord.send_message", "failed", 1, at, at, nil, nil, nil, "Timeout", "x"},
			"run_step_error_code_check"},
		{"a skipped step that was tried", insert,
			[]any{r.run, "node_2", 2, "reaction", "discord.send_message", "skipped", 1, nil, nil, nil, nil, nil, nil, nil},
			"skipped_never_tried"},
		{"a skipped step with dates", insert,
			[]any{r.run, "node_2", 2, "reaction", "discord.send_message", "skipped", 0, at, at, nil, nil, nil, nil, nil},
			"tried_has_dates"},
		{"a condition with a type", insert,
			[]any{r.run, "node_3", 2, "condition", "discord.send_message", "succeeded", 1, at, at, nil, "then", false, nil, nil},
			"type_of_reaction_only"},
		{"a succeeded condition without branch", insert,
			[]any{r.run, "node_3", 2, "condition", nil, "succeeded", 1, at, at, nil, nil, nil, nil, nil},
			"branch_of_succeeded_condition"},
		{"a reaction with a branch", insert,
			[]any{r.run, "node_2", 2, "reaction", "discord.send_message", "succeeded", 1, at, at, `{}`, "then", false, nil, nil},
			"branch_of_succeeded_condition"},
		{"an unknown branch", insert,
			[]any{r.run, "node_3", 2, "condition", nil, "succeeded", 1, at, at, nil, "main", false, nil, nil},
			"run_step_branch_check"},
	})
}

func TestRunStepSchemaGoesWithItsRun(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	r := insertRun(t, ctx, conn)
	_, err := conn.Exec(ctx, `INSERT INTO run_step (run_id, node_id, seq, kind, node_type, status, attempts)
		VALUES ($1, 'node_2', 1, 'reaction', 'discord.send_message', 'skipped', 0)`, r.run)
	if err != nil {
		t.Fatalf("insert a skipped step: %v", err)
	}
	if _, err := conn.Exec(ctx, "DELETE FROM workflow WHERE id = $1", r.workflow); err != nil {
		t.Fatal(err)
	}
	if rowExists(ctx, conn, "SELECT true FROM run_step WHERE run_id = $1", r.run) {
		t.Fatal("the step outlived its run")
	}
}

func TestRunStepSchemaGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	// ADR 0010: the worker writes the steps, the API reads the history.
	expectTableGrants(t, ctx, conn, "run_step", map[string][]string{
		"area_api":    {"SELECT"},
		"area_worker": {"SELECT", "INSERT", "UPDATE"},
	})
}
