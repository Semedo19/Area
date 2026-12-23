package database

import (
	"testing"

	"area/server/migrations"
)

// These tests check 00021 (ADR 0030): the confirmation of the accounts.

const insertConfirmation = `INSERT INTO account_confirmation (user_id, token_hash, expires_at) VALUES ($1, $2, now())`

func TestConfirmationSchemaRejectsInvalidRows(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	if _, err := conn.Exec(ctx, insertConfirmation, ownerID, make([]byte, 32)); err != nil {
		t.Fatalf("insert a link: %v", err)
	}
	const other = "00000000-0000-0000-0000-000000000098"
	if _, err := conn.Exec(ctx, "INSERT INTO user_account (id, email) VALUES ($1, 'other@example.com')", other); err != nil {
		t.Fatal(err)
	}

	another := append(make([]byte, 31), 1)
	expectViolations(t, ctx, conn, []violation{
		{"a second link of an account", insertConfirmation, []any{ownerID, another}, "account_confirmation_pkey"},
		{"the token of another account", insertConfirmation, []any{other, make([]byte, 32)},
			"account_confirmation_token_hash_key"},
		{"a token hash of 31 bytes", insertConfirmation, []any{other, make([]byte, 31)},
			"account_confirmation_token_hash_check"},
		{"a link of an unknown account", insertConfirmation, []any{"00000000-0000-0000-0000-000000000099", another},
			"account_confirmation_user_id_fkey"},
	})
}

func TestConfirmationSchemaDeletesTheLinkOfAnAccount(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	if _, err := conn.Exec(ctx, insertConfirmation, ownerID, make([]byte, 32)); err != nil {
		t.Fatal(err)
	}

	if _, err := conn.Exec(ctx, "DELETE FROM user_account WHERE id = $1", ownerID); err != nil {
		t.Fatalf("delete account: %v", err)
	}

	if rowExists(ctx, conn, "SELECT true FROM account_confirmation") {
		t.Fatal("the link outlived its account")
	}
}

func TestConfirmationSchemaGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	expectTableGrants(t, ctx, conn, "account_confirmation",
		map[string][]string{"area_api": {"SELECT", "INSERT", "UPDATE", "DELETE"}})
	// The API rewrites these columns of an account, never its id.
	for column, want := range map[string]bool{
		"email": true, "password_hash": true, "created_at": true, "confirmed_at": true, "id": false,
	} {
		var got bool
		if err := conn.QueryRow(ctx, "SELECT has_column_privilege('area_api', 'user_account', $1, 'UPDATE')", column).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("area_api UPDATE (%s) on user_account: got %t, want %t", column, got, want)
		}
	}
}

// The accounts created before 00021 already log in: they stay confirmed.
func TestConfirmationMigrationKeepsTheAccountsUsable(t *testing.T) {
	ctx, connConfig := isolatedSchema(t)
	if _, err := Migrate(ctx, connConfig, migrationsUpTo(t, 20)); err != nil {
		t.Fatalf("migrate to 00020: %v", err)
	}
	conn := connect(t, ctx, connConfig)
	if _, err := conn.Exec(ctx, "INSERT INTO user_account (id, email) VALUES ($1, 'owner@example.com')", ownerID); err != nil {
		t.Fatal(err)
	}

	if _, err := Migrate(ctx, connConfig, migrations.FS); err != nil {
		t.Fatalf("migrate from 00020: %v", err)
	}

	var before, after bool
	if err := conn.QueryRow(ctx, "SELECT confirmed_at IS NOT NULL FROM user_account WHERE id = $1", ownerID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx,
		"INSERT INTO user_account (email) VALUES ('new@example.com') RETURNING confirmed_at IS NOT NULL").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !before || after {
		t.Fatalf("confirmed: %t before the migration, %t after, want true, then false", before, after)
	}
}
