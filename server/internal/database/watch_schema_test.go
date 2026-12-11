package database

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// These tests check the watch table of 00011 (ADR 0010): what the scheduler
// polls, shared by the workflows that watch the same thing.

// missingID is an id that no row has.
const missingID = "00000000-0000-0000-0000-000000000099"

// insertWatch creates a GitHub subscription of the test account and a watch
// of it, and returns their ids.
func insertWatch(t *testing.T, ctx context.Context, conn *pgx.Conn) (subscription, watch string) {
	t.Helper()
	err := conn.QueryRow(ctx, "INSERT INTO subscription (user_id, service) VALUES ($1, 'github') RETURNING id",
		ownerID).Scan(&subscription)
	if err != nil {
		t.Fatalf("insert a subscription: %v", err)
	}
	err = conn.QueryRow(ctx, `INSERT INTO watch (subscription_id, action, params, cursor)
		VALUES ($1, 'github.issue_opened', '{"repo": "a/b"}', now()) RETURNING id`, subscription).Scan(&watch)
	if err != nil {
		t.Fatalf("insert a watch: %v", err)
	}
	return subscription, watch
}

// violation is a statement that a constraint must refuse.
type violation struct {
	name, sql  string
	args       []any
	constraint string
}

// expectViolations runs each statement in its own transaction, rolled back at
// the end, and checks that the expected constraint refuses it.
func expectViolations(t *testing.T, ctx context.Context, conn *pgx.Conn, cases []violation) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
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

// expectTableGrants checks the rights of the 4 service roles on table: the
// privileges listed in want, and none other, TRUNCATE included.
func expectTableGrants(t *testing.T, ctx context.Context, conn *pgx.Conn, table string, want map[string][]string) {
	t.Helper()
	for _, role := range []string{"area_api", "area_scheduler", "area_worker", "area_connectors"} {
		for _, privilege := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE"} {
			var got bool
			err := conn.QueryRow(ctx, "SELECT has_table_privilege($1, $2, $3)", role, table, privilege).Scan(&got)
			if err != nil {
				t.Fatalf("has_table_privilege(%s, %s, %s): %v", role, table, privilege, err)
			}
			if expected := slices.Contains(want[role], privilege); got != expected {
				t.Errorf("%s %s on %s: got %t, want %t", role, privilege, table, got, expected)
			}
		}
	}
}

func TestWatchSchemaRejectsInvalidRows(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	subscription, _ := insertWatch(t, ctx, conn)

	const insert = "INSERT INTO watch (subscription_id, action, params, cursor) VALUES ($1, $2, $3, now())"
	expectViolations(t, ctx, conn, []violation{
		{"a second watch of the same thing", insert,
			[]any{subscription, "github.issue_opened", `{"repo": "a/b"}`}, "watch_subscription_id_action_params_key"},
		{"the same params in another key order and spacing", insert,
			[]any{subscription, "github.issue_opened", `{ "repo" : "a/b" }`}, "watch_subscription_id_action_params_key"},
		{"a watch of a missing subscription", insert,
			[]any{missingID, "github.issue_opened", "{}"}, "watch_subscription_id_fkey"},
		{"an action without its service", insert,
			[]any{subscription, "issue_opened", "{}"}, "watch_action_check"},
		{"params that are not an object", insert,
			[]any{subscription, "github.issue_closed", "[]"}, "watch_params_check"},
	})
}

func TestWatchSchemaDeletesWatchesWithTheirSubscription(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	subscription, _ := insertWatch(t, ctx, conn)

	if _, err := conn.Exec(ctx, "DELETE FROM subscription WHERE id = $1", subscription); err != nil {
		t.Fatalf("delete the subscription: %v", err)
	}
	if rowExists(ctx, conn, "SELECT true FROM watch") {
		t.Fatal("the watch outlived its subscription")
	}
}

func TestWatchSchemaGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	// ADR 0010: the scheduler only.
	expectTableGrants(t, ctx, conn, "watch", map[string][]string{
		"area_scheduler": {"SELECT", "INSERT", "UPDATE", "DELETE"},
	})
}
