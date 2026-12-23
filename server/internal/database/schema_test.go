package database

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"area/server/migrations"
)

// These tests apply the real migrations of server/migrations to an empty
// schema, then check that PostgreSQL itself enforces the workflow model of
// ADR 0007, whatever the Go code does. PostgreSQL refuses the forbidden
// shapes that fit in one row. The rules that span several rows stay with the
// server, and TestWorkflowSchemaLeavesMultiRowRulesToTheServer lists them.

// ownerID is the account that owns the workflows of these tests.
const ownerID = "00000000-0000-0000-0000-000000000001"

// node is one row of workflow_node. An empty typ stands for NULL.
type node struct {
	id, kind, branch string
	position         int
	typ              string
}

func trigger() node {
	return node{"trigger", "trigger", "main", 0, "github.issue_opened"}
}

func reaction(id, branch string, position int) node {
	return node{id, "reaction", branch, position, "discord.send_message"}
}

func condition(id string, position int) node {
	return node{id, "condition", "main", position, ""}
}

// mvpWorkflow is the workflow of the MVP: a trigger, a condition, two
// reactions when it holds and one when it does not.
func mvpWorkflow() []node {
	return []node{
		trigger(),
		condition("node_1", 1),
		reaction("node_2", "then", 0),
		reaction("node_3", "then", 1),
		reaction("node_4", "else", 0),
	}
}

func TestWorkflowSchemaAcceptsValidShapes(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	cases := map[string][]node{
		"AREA, a trigger and one reaction": {
			trigger(),
			reaction("node_1", "main", 1),
		},
		"five reactions, no maximum of four": {
			trigger(),
			reaction("node_1", "main", 1),
			reaction("node_2", "main", 2),
			reaction("node_3", "main", 3),
			reaction("node_4", "main", 4),
			reaction("node_5", "main", 5),
		},
		"condition with both branches": mvpWorkflow(),
		"condition with an empty branch": {
			trigger(),
			condition("node_1", 1),
			reaction("node_2", "then", 0),
		},
	}
	for name, nodes := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := insertWorkflow(ctx, conn, nodes); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWorkflowSchemaRejectsInvalidShapes(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	id, err := insertWorkflow(ctx, conn, mvpWorkflow())
	if err != nil {
		t.Fatal(err)
	}

	const insertNode = `INSERT INTO workflow_node (workflow_id, node_id, kind, branch, position, type, params)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`
	cases := []struct {
		name       string
		sql        string
		args       []any
		constraint string // the constraint that must refuse the statement
	}{
		{"a second trigger", insertNode,
			[]any{id, "node_9", "trigger", "main", 9, "github.issue_opened", "{}"}, "trigger_comes_first"},
		// At main/0 the trigger is in its place: only its name is wrong. The
		// CHECK constraints run before the unique key on (branch, position).
		{"a trigger not named trigger", insertNode,
			[]any{id, "node_9", "trigger", "main", 0, "github.issue_opened", "{}"}, "trigger_is_named_trigger"},
		{"a reaction named trigger", insertNode,
			[]any{id, "trigger", "reaction", "then", 9, "x", "{}"}, "trigger_is_named_trigger"},
		{"an unknown kind", insertNode,
			[]any{id, "node_9", "loop", "main", 9, "x", "{}"}, "workflow_node_kind_check"},
		{"an unknown branch", insertNode,
			[]any{id, "node_9", "reaction", "side", 9, "x", "{}"}, "workflow_node_branch_check"},
		{"a negative position", insertNode,
			[]any{id, "node_9", "reaction", "then", -1, "x", "{}"}, "workflow_node_position_check"},
		{"a second condition", insertNode,
			[]any{id, "node_9", "condition", "main", 9, nil, "{}"}, "one_condition_per_workflow"},
		{"a condition inside a branch", insertNode,
			[]any{id, "node_9", "condition", "then", 9, nil, "{}"}, "branches_hold_reactions"},
		{"a typed condition", insertNode,
			[]any{id, "node_9", "condition", "main", 9, "x", "{}"}, "only_condition_untyped"},
		{"a reaction without type", insertNode,
			[]any{id, "node_9", "reaction", "then", 9, nil, "{}"}, "only_condition_untyped"},
		{"two nodes at the same place", insertNode,
			[]any{id, "node_9", "reaction", "then", 0, "x", "{}"}, "workflow_node_workflow_id_branch_position_key"},
		{"a node id used twice", insertNode,
			[]any{id, "node_2", "reaction", "then", 9, "x", "{}"}, "workflow_node_pkey"},
		{"a malformed node id", insertNode,
			[]any{id, "node_0", "reaction", "then", 9, "x", "{}"}, "workflow_node_node_id_check"},
		{"params that are not an object", insertNode,
			[]any{id, "node_9", "reaction", "then", 9, "x", "[]"}, "workflow_node_params_check"},
		{"a node of a missing workflow", insertNode,
			[]any{"00000000-0000-0000-0000-000000000099", "node_9", "reaction", "then", 9, "x", "{}"}, "workflow_node_workflow_id_fkey"},
		{"a workflow of a missing account",
			"INSERT INTO workflow (user_id, name) VALUES ($1, 'x')",
			[]any{"00000000-0000-0000-0000-000000000099"}, "workflow_user_id_fkey"},
		{"an empty name",
			"UPDATE workflow SET name = '' WHERE id = $1",
			[]any{id}, "workflow_name_check"},
		{"a name of 101 characters",
			"UPDATE workflow SET name = $2 WHERE id = $1",
			[]any{id, strings.Repeat("a", 101)}, "workflow_name_check"},
		{"a version of 0",
			"UPDATE workflow SET version = 0 WHERE id = $1",
			[]any{id}, "workflow_version_check"},
		{"a next node number of 0",
			"UPDATE workflow SET next_node_seq = 0 WHERE id = $1",
			[]any{id}, "workflow_next_node_seq_check"},
		{"an unknown pause policy",
			"UPDATE workflow SET pause_policy = 'later' WHERE id = $1",
			[]any{id}, "workflow_pause_policy_check"},
		{"an active workflow without activation date",
			"UPDATE workflow SET active = true WHERE id = $1",
			[]any{id}, "active_has_activation_date"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Each case runs in its own transaction, rolled back at the
			// end, so that the cases do not depend on each other.
			tx, err := conn.Begin(ctx)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback(ctx) }()

			_, err = tx.Exec(ctx, tc.sql, tc.args...)

			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.ConstraintName != tc.constraint {
				t.Fatalf("got error %v, want a violation of %s", err, tc.constraint)
			}
		})
	}
}

// TestWorkflowSchemaLeavesMultiRowRulesToTheServer lists shapes that the
// database accepts although the model forbids them: each rule spans several
// rows, or depends on the workflow row. The validation of the server (#42)
// must refuse every one of them on save. Each case breaks a single rule,
// except the empty workflow: without a trigger, no other node can take
// main/0, so it also has no reaction.
func TestWorkflowSchemaLeavesMultiRowRulesToTheServer(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	cases := map[string][]node{
		// The trigger is guaranteed by the shape of the API, not by the database.
		"no node at all": {},
		"a trigger and no reaction": {
			trigger(),
		},
		"a reaction after the condition in the main chain": {
			trigger(),
			condition("node_1", 1),
			reaction("node_2", "main", 2),
			reaction("node_3", "then", 0),
		},
		"a gap in the positions": {
			trigger(),
			reaction("node_1", "main", 2),
		},
		"a condition with both branches empty": {
			trigger(),
			reaction("node_1", "main", 1),
			condition("node_2", 2),
		},
		"a branch without a condition": {
			trigger(),
			reaction("node_1", "main", 1),
			reaction("node_2", "then", 0),
		},
		// next_node_seq keeps its default of 1: the API must keep it above
		// every node_N, so that a deleted id is never given again.
		"a node number not below next_node_seq": {
			trigger(),
			reaction("node_42", "main", 1),
		},
	}
	for name, nodes := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := insertWorkflow(ctx, conn, nodes); err != nil {
				t.Fatalf("refused by the database, but left to the server: %v", err)
			}
		})
	}
}

func TestWorkflowSchemaDeletesWorkflowsWithTheirAccount(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	if _, err := insertWorkflow(ctx, conn, mvpWorkflow()); err != nil {
		t.Fatal(err)
	}

	if _, err := conn.Exec(ctx, "DELETE FROM user_account WHERE id = $1", ownerID); err != nil {
		t.Fatalf("delete account: %v", err)
	}

	var workflows, nodes int
	err := conn.QueryRow(ctx,
		"SELECT (SELECT count(*) FROM workflow), (SELECT count(*) FROM workflow_node)").Scan(&workflows, &nodes)
	if err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if workflows != 0 || nodes != 0 {
		t.Fatalf("%d workflows and %d nodes left, want none", workflows, nodes)
	}
}

func TestWorkflowSchemaGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	all := []string{"SELECT", "INSERT", "UPDATE", "DELETE"}
	read := []string{"SELECT"}
	// Rights of each service role (ADR 0010, ADR 0014). A table or a
	// privilege left out must be refused.
	want := map[string]map[string][]string{
		"area_api": {
			// plus UPDATE of some columns, for the confirmation (00021), a
			// column grant that has_table_privilege does not count
			"user_account": {"SELECT", "INSERT"},
			// plus UPDATE (last_seen_at), another column grant
			"user_session":  {"SELECT", "INSERT", "DELETE"},
			"workflow":      all,
			"workflow_node": all,
		},
		"area_scheduler":  {"workflow": read, "workflow_node": read},
		"area_worker":     {"workflow": read, "workflow_node": read},
		"area_connectors": {},
	}
	for role, tables := range want {
		for _, table := range []string{"user_account", "user_session", "workflow", "workflow_node"} {
			for _, privilege := range all {
				var got bool
				err := conn.QueryRow(ctx, "SELECT has_table_privilege($1, $2, $3)",
					role, table, privilege).Scan(&got)
				if err != nil {
					t.Fatalf("has_table_privilege(%s, %s, %s): %v", role, table, privilege, err)
				}
				if expected := slices.Contains(tables[table], privilege); got != expected {
					t.Errorf("%s %s on %s: got %t, want %t", role, privilege, table, got, expected)
				}
			}
		}
	}
}

// TestWorkflowSchemaAPICreatesWorkflow shows that area_api can write a
// workflow with its own role. The foreign key to user_account is checked with
// the rights of the table owner, not of the caller.
func TestWorkflowSchemaAPICreatesWorkflow(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	apiConfig := connConfigFromEnv(t, envAPIURL)
	schema := migratorConfig.RuntimeParams["search_path"]
	if _, err := migrator.Exec(ctx, "GRANT USAGE ON SCHEMA "+schema+" TO area_api"); err != nil {
		t.Fatalf("grant usage on the test schema: %v", err)
	}
	apiConfig.RuntimeParams["search_path"] = schema
	api := connect(t, ctx, apiConfig)

	if _, err := insertWorkflow(ctx, api, mvpWorkflow()); err != nil {
		t.Fatalf("area_api: %v", err)
	}
}

// migratedSchema applies the migrations of server/migrations to an empty
// schema, creates the account ownerID, and returns a connection to it as
// area_migrator, closed at the end of the test.
func migratedSchema(t *testing.T) (context.Context, *pgx.ConnConfig, *pgx.Conn) {
	t.Helper()
	ctx, connConfig := isolatedSchema(t)
	if _, err := Migrate(ctx, connConfig, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	conn := connect(t, ctx, connConfig)
	if _, err := conn.Exec(ctx, "INSERT INTO user_account (id, email) VALUES ($1, 'owner@example.com')", ownerID); err != nil {
		t.Fatalf("create account: %v", err)
	}
	return ctx, connConfig, conn
}

func connect(t *testing.T, ctx context.Context, connConfig *pgx.ConnConfig) *pgx.Conn {
	t.Helper()
	conn, err := pgx.ConnectConfig(ctx, connConfig)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	// Registered after the cleanup of isolatedSchema, so it runs before it:
	// the connection is closed before its schema is dropped.
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// querier is what insertWorkflow needs, met by both *pgx.Conn and pgx.Tx.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// insertWorkflow creates a workflow owned by ownerID with the given nodes,
// and returns its id.
func insertWorkflow(ctx context.Context, q querier, nodes []node) (string, error) {
	var id string
	err := q.QueryRow(ctx, "INSERT INTO workflow (user_id, name) VALUES ($1, 'test') RETURNING id", ownerID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert workflow: %w", err)
	}
	for _, n := range nodes {
		_, err := q.Exec(ctx, `INSERT INTO workflow_node (workflow_id, node_id, kind, branch, position, type)
			VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))`, id, n.id, n.kind, n.branch, n.position, n.typ)
		if err != nil {
			return "", fmt.Errorf("insert node %s: %w", n.id, err)
		}
	}
	return id, nil
}
