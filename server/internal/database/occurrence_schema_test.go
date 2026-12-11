package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

// These tests check the occurrence table of 00012 (ADR 0010): an item
// recorded once per watch, the deduplication of the hooks.

// insertOccurrence records the item "42" of watch, and returns its id.
func insertOccurrence(t *testing.T, ctx context.Context, conn *pgx.Conn, watch string) string {
	t.Helper()
	var id string
	err := conn.QueryRow(ctx, `INSERT INTO occurrence (watch_id, external_id, occurred_at)
		VALUES ($1, '42', now()) RETURNING id`, watch).Scan(&id)
	if err != nil {
		t.Fatalf("insert an occurrence: %v", err)
	}
	return id
}

func TestOccurrenceSchemaRejectsInvalidRows(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	_, watch := insertWatch(t, ctx, conn)
	insertOccurrence(t, ctx, conn, watch)

	const insert = "INSERT INTO occurrence (watch_id, external_id, occurred_at) VALUES ($1, $2, now())"
	expectViolations(t, ctx, conn, []violation{
		{"a second occurrence of the same item", insert, []any{watch, "42"}, "occurrence_watch_id_external_id_key"},
		{"an occurrence without id", insert, []any{watch, ""}, "occurrence_external_id_check"},
		{"an occurrence of a missing watch", insert, []any{missingID, "43"}, "occurrence_watch_id_fkey"},
	})
}

func TestOccurrenceSchemaDeletesOccurrencesWithTheirWatch(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	subscription, watch := insertWatch(t, ctx, conn)
	insertOccurrence(t, ctx, conn, watch)

	// Deleting the subscription deletes its watches, then their occurrences.
	if _, err := conn.Exec(ctx, "DELETE FROM subscription WHERE id = $1", subscription); err != nil {
		t.Fatalf("delete the subscription: %v", err)
	}
	if rowExists(ctx, conn, "SELECT true FROM occurrence") {
		t.Fatal("the occurrence outlived its watch")
	}
}

func TestOccurrenceSchemaGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	// ADR 0010: the scheduler records and purges, and never changes one.
	expectTableGrants(t, ctx, conn, "occurrence", map[string][]string{
		"area_scheduler": {"SELECT", "INSERT", "DELETE"},
	})
}
