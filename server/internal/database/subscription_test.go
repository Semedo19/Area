package database

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// These tests check the subscription table of 00010 (ADR 0008, ADR 0010):
// one per user and per service, its state, and who may read or write it.

// subscriptionColumns are the columns that the API and the scheduler read.
var subscriptionColumns = []string{"id", "user_id", "service", "state", "reconnected_at"}

func TestSubscriptionSchemaAcceptsValidRows(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	var state string
	var reconnectedAt *string
	err := conn.QueryRow(ctx, `INSERT INTO subscription (user_id, service) VALUES ($1, 'google_calendar')
		RETURNING state, reconnected_at::text`, ownerID).Scan(&state, &reconnectedAt)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if state != "active" || reconnectedAt != nil {
		t.Fatalf("new subscription: state %q, reconnected_at %v; want active and NULL", state, reconnectedAt)
	}

	// Gmail and Calendar are two services, so two subscriptions (ADR 0008).
	if _, err := conn.Exec(ctx, "INSERT INTO subscription (user_id, service) VALUES ($1, 'gmail')", ownerID); err != nil {
		t.Fatalf("second service of the same user: %v", err)
	}
	if _, err := conn.Exec(ctx, `UPDATE subscription SET state = 'needs_reconnect' WHERE service = 'gmail'`); err != nil {
		t.Fatalf("set needs_reconnect: %v", err)
	}
}

func TestSubscriptionSchemaRejectsInvalidRows(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	if _, err := conn.Exec(ctx, "INSERT INTO subscription (user_id, service) VALUES ($1, 'github')", ownerID); err != nil {
		t.Fatal(err)
	}

	const insert = "INSERT INTO subscription (user_id, service, state) VALUES ($1, $2, $3)"
	cases := []struct {
		name       string
		args       []any
		constraint string // the constraint that must refuse the row
	}{
		{"a second subscription to the same service", []any{ownerID, "github", "active"}, "subscription_user_id_service_key"},
		{"a service of a missing account", []any{"00000000-0000-0000-0000-000000000099", "gmail", "active"}, "subscription_user_id_fkey"},
		{"an unknown state", []any{ownerID, "gmail", "revoked"}, "subscription_state_check"},
		{"a service with a capital letter", []any{ownerID, "GitHub", "active"}, "subscription_service_check"},
		{"a service starting with a digit", []any{ownerID, "1password", "active"}, "subscription_service_check"},
		{"an empty service", []any{ownerID, "", "active"}, "subscription_service_check"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Each case runs in its own transaction, rolled back at the end.
			tx, err := conn.Begin(ctx)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback(ctx) }()

			_, err = tx.Exec(ctx, insert, tc.args...)

			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.ConstraintName != tc.constraint {
				t.Fatalf("got error %v, want a violation of %s", err, tc.constraint)
			}
		})
	}
}

func TestSubscriptionSchemaDeletesSubscriptionsWithTheirAccount(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	if _, err := conn.Exec(ctx, "INSERT INTO subscription (user_id, service) VALUES ($1, 'github')", ownerID); err != nil {
		t.Fatal(err)
	}

	if _, err := conn.Exec(ctx, "DELETE FROM user_account WHERE id = $1", ownerID); err != nil {
		t.Fatalf("delete account: %v", err)
	}

	var left int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM subscription").Scan(&left); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if left != 0 {
		t.Fatalf("%d subscriptions left, want none", left)
	}
}

func TestSubscriptionSchemaGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	all := []string{"SELECT", "INSERT", "UPDATE", "DELETE"}
	// Rights on the whole table (ADR 0010): only the connectors have any.
	// TRUNCATE is refused to everyone.
	for _, role := range []string{"area_api", "area_scheduler", "area_worker", "area_connectors"} {
		for _, privilege := range append(all, "TRUNCATE") {
			var got bool
			err := conn.QueryRow(ctx, "SELECT has_table_privilege($1, 'subscription', $2)", role, privilege).Scan(&got)
			if err != nil {
				t.Fatalf("has_table_privilege(%s, %s): %v", role, privilege, err)
			}
			if expected := role == "area_connectors" && privilege != "TRUNCATE"; got != expected {
				t.Errorf("%s %s on subscription: got %t, want %t", role, privilege, got, expected)
			}
		}
	}

	// Column rights of the roles that only read. has_column_privilege also
	// counts the rights on the whole table.
	readers := map[string][]string{
		"area_api":       {"SELECT"},
		"area_scheduler": {"SELECT"},
		"area_worker":    {},
	}
	for role, granted := range readers {
		for _, column := range subscriptionColumns {
			for _, privilege := range []string{"SELECT", "INSERT", "UPDATE"} {
				var got bool
				err := conn.QueryRow(ctx, "SELECT has_column_privilege($1, 'subscription', $2, $3)",
					role, column, privilege).Scan(&got)
				if err != nil {
					t.Fatalf("has_column_privilege(%s, %s, %s): %v", role, column, privilege, err)
				}
				if expected := slices.Contains(granted, privilege); got != expected {
					t.Errorf("%s %s on subscription.%s: got %t, want %t", role, privilege, column, got, expected)
				}
			}
		}
	}
}

// TestSubscriptionSchemaClosesLaterColumnsToReaders shows why the API and the
// scheduler get a grant per column: a column added later, such as the tokens
// of #39, stays closed to them, while the connectors reach it through their
// rights on the whole table. The column is added in a transaction rolled
// back at the end.
func TestSubscriptionSchemaClosesLaterColumnsToReaders(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "ALTER TABLE subscription ADD COLUMN probe text"); err != nil {
		t.Fatalf("add a column: %v", err)
	}

	want := map[string]bool{"area_api": false, "area_scheduler": false, "area_connectors": true}
	for role, expected := range want {
		var got bool
		err := tx.QueryRow(ctx, "SELECT has_column_privilege($1, 'subscription', 'probe', 'SELECT')", role).Scan(&got)
		if err != nil {
			t.Fatalf("has_column_privilege(%s): %v", role, err)
		}
		if got != expected {
			t.Errorf("%s SELECT on a column added later: got %t, want %t", role, got, expected)
		}
	}
}

// TestSubscriptionSchemaWorksWithTheServiceRoles plays the life of a
// subscription with the real roles: the connectors record it and mark it to
// reconnect, the API and the scheduler read it, the worker cannot.
func TestSubscriptionSchemaWorksWithTheServiceRoles(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	connectors := rolePool(t, ctx, migrator, migratorConfig, envConnectorsURL, "area_connectors")
	api := rolePool(t, ctx, migrator, migratorConfig, envAPIURL, "area_api")
	scheduler := rolePool(t, ctx, migrator, migratorConfig, envSchedulerURL, "area_scheduler")
	worker := rolePool(t, ctx, migrator, migratorConfig, envWorkerURL, "area_worker")

	// The foreign key to user_account is checked with the rights of the
	// table owner: the connectors need no right on the accounts.
	if _, err := connectors.Exec(ctx, "INSERT INTO subscription (user_id, service) VALUES ($1, 'github')", ownerID); err != nil {
		t.Fatalf("area_connectors records a subscription: %v", err)
	}
	if _, err := connectors.Exec(ctx, "UPDATE subscription SET state = 'needs_reconnect' WHERE user_id = $1", ownerID); err != nil {
		t.Fatalf("area_connectors marks it to reconnect: %v", err)
	}

	const read = `SELECT id, user_id, service, state, reconnected_at FROM subscription
		WHERE user_id = $1 AND service = 'github'`
	for role, pool := range map[string]*pgxpool.Pool{"area_api": api, "area_scheduler": scheduler} {
		var id, userID, service, state string
		var reconnectedAt *time.Time
		if err := pool.QueryRow(ctx, read, ownerID).Scan(&id, &userID, &service, &state, &reconnectedAt); err != nil {
			t.Fatalf("%s reads the subscription: %v", role, err)
		}
		if state != "needs_reconnect" {
			t.Errorf("%s reads state %q, want needs_reconnect", role, state)
		}
	}

	refused := map[string]struct {
		pool *pgxpool.Pool
		sql  string
		args []any
	}{
		"area_api changes the state": {api, "UPDATE subscription SET state = 'active'", nil},
		"area_scheduler adds a subscription": {scheduler,
			"INSERT INTO subscription (user_id, service) VALUES ($1, 'gmail')", []any{ownerID}},
		"area_worker reads the subscriptions": {worker, "SELECT service FROM subscription", nil},
	}
	for name, tc := range refused {
		t.Run(name, func(t *testing.T) {
			_, err := tc.pool.Exec(ctx, tc.sql, tc.args...)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != insufficientPrivilege {
				t.Fatalf("got error %v, want PostgreSQL error %s (permission denied)", err, insufficientPrivilege)
			}
		})
	}
}
