package database

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// These tests check 00020 (ADR 0029): the external identities of the
// accounts, and the OIDC logins in progress.

const (
	insertIdentity = `INSERT INTO user_identity (issuer, subject, user_id) VALUES ($1, $2, $3)`
	insertLogin    = `INSERT INTO oidc_login (state_hash, binding_hash, client, nonce, code_verifier, expires_at)
		VALUES ($1, $2, $3, $4, $5, now() + interval '10 minutes')`
	testIssuer = "https://issuer.example"
)

func TestOIDCSchemaAcceptsAnIdentityAndALogin(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	if _, err := conn.Exec(ctx, insertIdentity, testIssuer, "1234567890", ownerID); err != nil {
		t.Fatalf("insert an identity: %v", err)
	}
	_, err := conn.Exec(ctx, insertLogin,
		make([]byte, 32), make([]byte, 32), "mobile", strings.Repeat("n", 43), strings.Repeat("v", 43))
	if err != nil {
		t.Fatalf("insert a login: %v", err)
	}
}

// One identity belongs to one account: a second row for it is refused.
func TestOIDCSchemaRejectsAnIdentityTwice(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	if _, err := conn.Exec(ctx, insertIdentity, testIssuer, "sub", ownerID); err != nil {
		t.Fatal(err)
	}

	_, err := conn.Exec(ctx, insertIdentity, testIssuer, "sub", ownerID)

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "user_identity_pkey" {
		t.Fatalf("got error %v, want a violation of user_identity_pkey", err)
	}
}

func TestOIDCSchemaRejectsInvalidRows(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	hash, nonce, verifier := make([]byte, 32), strings.Repeat("n", 43), strings.Repeat("v", 43)
	expectViolations(t, ctx, conn, []violation{
		{"an empty issuer", insertIdentity, []any{"", "sub", ownerID}, "user_identity_issuer_check"},
		{"an empty subject", insertIdentity, []any{testIssuer, "", ownerID}, "user_identity_subject_check"},
		{"a subject of 256 characters", insertIdentity, []any{testIssuer, strings.Repeat("s", 256), ownerID},
			"user_identity_subject_check"},
		{"an identity of an unknown account", insertIdentity,
			[]any{testIssuer, "sub", "00000000-0000-0000-0000-000000000099"}, "user_identity_user_id_fkey"},
		{"a state hash of 31 bytes", insertLogin, []any{make([]byte, 31), hash, "web", nonce, verifier},
			"oidc_login_state_hash_check"},
		{"a binding hash of 33 bytes", insertLogin, []any{hash, make([]byte, 33), "web", nonce, verifier},
			"oidc_login_binding_hash_check"},
		{"an unknown client", insertLogin, []any{hash, hash, "desktop", nonce, verifier}, "oidc_login_client_check"},
		{"a nonce of 42 characters", insertLogin, []any{hash, hash, "web", nonce[:42], verifier}, "oidc_login_nonce_check"},
		{"a nonce out of base64url", insertLogin, []any{hash, hash, "web", strings.Repeat("+", 43), verifier},
			"oidc_login_nonce_check"},
		{"a verifier of 42 characters", insertLogin, []any{hash, hash, "web", nonce, verifier[:42]},
			"oidc_login_code_verifier_check"},
	})
}

func TestOIDCSchemaDeletesTheIdentitiesOfAnAccount(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	if _, err := conn.Exec(ctx, insertIdentity, testIssuer, "sub", ownerID); err != nil {
		t.Fatal(err)
	}

	if _, err := conn.Exec(ctx, "DELETE FROM user_account WHERE id = $1", ownerID); err != nil {
		t.Fatalf("delete account: %v", err)
	}

	var left int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM user_identity").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("%d identities left, want none", left)
	}
}

func TestOIDCSchemaGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	expectTableGrants(t, ctx, conn, "user_identity", map[string][]string{"area_api": {"SELECT", "INSERT"}})
	expectTableGrants(t, ctx, conn, "oidc_login", map[string][]string{"area_api": {"SELECT", "INSERT", "DELETE"}})
}
