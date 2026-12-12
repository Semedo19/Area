package database

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// These tests check 00014 (ADR 0008, ADR 0016): the token columns of a
// subscription, and the states of the link flows in progress; and 00016
// (ADR 0019): the account that a subscription links.

// tokenColumns are the columns of a subscription that only the connectors
// read and write: the delegated tokens, and the linked account.
var tokenColumns = []string{"access_token", "refresh_token", "access_token_expires_at", "account"}

func TestLinkSchemaKeepsTheTokensToTheConnectors(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	want := map[string]bool{"area_api": false, "area_scheduler": false, "area_worker": false, "area_connectors": true}
	for role, expected := range want {
		for _, column := range tokenColumns {
			for _, privilege := range []string{"SELECT", "UPDATE"} {
				var got bool
				err := conn.QueryRow(ctx, "SELECT has_column_privilege($1, 'subscription', $2, $3)",
					role, column, privilege).Scan(&got)
				if err != nil {
					t.Fatalf("has_column_privilege(%s, %s, %s): %v", role, column, privilege, err)
				}
				if got != expected {
					t.Errorf("%s %s on subscription.%s: got %t, want %t", role, privilege, column, got, expected)
				}
			}
		}
	}
}

// An empty account would pass for a linked one: a service without an account
// leaves it NULL.
func TestLinkSchemaRejectsAnEmptyAccount(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	_, err := conn.Exec(ctx, `INSERT INTO subscription (user_id, service, account) VALUES ($1, 'discord', '')`, ownerID)

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "subscription_account_check" {
		t.Fatalf("got error %v, want a violation of subscription_account_check", err)
	}
}

func TestLinkSchemaAcceptsAState(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	_, err := conn.Exec(ctx, `INSERT INTO oauth_state (state_hash, user_id, service, client, code_verifier, expires_at)
		VALUES ($1, $2, 'github', 'web', $3, now() + interval '10 minutes')`,
		make([]byte, 32), ownerID, strings.Repeat("v", 43))
	if err != nil {
		t.Fatalf("insert a state: %v", err)
	}
}

func TestLinkSchemaRejectsInvalidStates(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	const insert = `INSERT INTO oauth_state (state_hash, user_id, service, client, code_verifier, expires_at)
		VALUES ($1, $2, $3, $4, $5, now())`
	verifier := strings.Repeat("v", 43)
	cases := []struct {
		name       string
		args       []any
		constraint string
	}{
		{"a hash of 31 bytes", []any{make([]byte, 31), ownerID, "github", "web", verifier}, "oauth_state_state_hash_check"},
		{"an unknown account", []any{make([]byte, 32), "00000000-0000-0000-0000-000000000099", "github", "web", verifier}, "oauth_state_user_id_fkey"},
		{"a service out of the pattern", []any{make([]byte, 32), ownerID, "GitHub", "web", verifier}, "oauth_state_service_check"},
		{"an unknown client", []any{make([]byte, 32), ownerID, "github", "desktop", verifier}, "oauth_state_client_check"},
		{"a verifier of 42 characters", []any{make([]byte, 32), ownerID, "github", "web", verifier[:42]}, "oauth_state_code_verifier_check"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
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

func TestLinkSchemaDeletesTheStatesOfAnAccount(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	_, err := conn.Exec(ctx, `INSERT INTO oauth_state (state_hash, user_id, service, client, code_verifier, expires_at)
		VALUES ($1, $2, 'github', 'mobile', $3, now())`, make([]byte, 32), ownerID, strings.Repeat("v", 43))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := conn.Exec(ctx, "DELETE FROM user_account WHERE id = $1", ownerID); err != nil {
		t.Fatalf("delete account: %v", err)
	}

	var left int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM oauth_state").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("%d states left, want none", left)
	}
}

func TestLinkSchemaStateGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	granted := map[string][]string{
		"area_api":        {"SELECT", "INSERT", "DELETE"},
		"area_scheduler":  {},
		"area_worker":     {},
		"area_connectors": {},
	}
	for role, privileges := range granted {
		for _, privilege := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE"} {
			var got bool
			err := conn.QueryRow(ctx, "SELECT has_table_privilege($1, 'oauth_state', $2)", role, privilege).Scan(&got)
			if err != nil {
				t.Fatalf("has_table_privilege(%s, %s): %v", role, privilege, err)
			}
			expected := false
			for _, p := range privileges {
				expected = expected || p == privilege
			}
			if got != expected {
				t.Errorf("%s %s on oauth_state: got %t, want %t", role, privilege, got, expected)
			}
		}
	}
}
