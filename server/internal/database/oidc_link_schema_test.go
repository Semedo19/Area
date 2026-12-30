package database

import (
	"strings"
	"testing"
)

// These tests check 00022 (ADR 0034): the links of an identity in progress,
// and one identity at most per account and issuer.

const insertLink = `INSERT INTO oidc_link (state_hash, user_id, client, nonce, code_verifier, expires_at)
	VALUES ($1, $2, $3, $4, $5, now() + interval '10 minutes')`

func TestOIDCLinkSchemaRejectsInvalidRows(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	hash, nonce, verifier := make([]byte, 32), strings.Repeat("n", 43), strings.Repeat("v", 43)
	if _, err := conn.Exec(ctx, insertIdentity, testIssuer, "sub", ownerID); err != nil {
		t.Fatal(err)
	}
	expectViolations(t, ctx, conn, []violation{
		{"a second identity of an account", insertIdentity, []any{testIssuer, "other-sub", ownerID}, "user_identity_user_id_issuer_key"},
		{"a state hash of 31 bytes", insertLink, []any{make([]byte, 31), ownerID, "web", nonce, verifier},
			"oidc_link_state_hash_check"},
		{"an unknown account", insertLink, []any{hash, "00000000-0000-0000-0000-000000000099", "web", nonce, verifier},
			"oidc_link_user_id_fkey"},
		{"an unknown client", insertLink, []any{hash, ownerID, "desktop", nonce, verifier}, "oidc_link_client_check"},
		{"a nonce of 42 characters", insertLink, []any{hash, ownerID, "web", nonce[:42], verifier}, "oidc_link_nonce_check"},
		{"a verifier of 42 characters", insertLink, []any{hash, ownerID, "web", nonce, verifier[:42]},
			"oidc_link_code_verifier_check"},
	})
}

// Another provider in the configuration: the account may link its identity.
func TestOIDCLinkSchemaAcceptsAnIdentityOfAnotherIssuer(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	for _, issuer := range []string{testIssuer, "https://other.example"} {
		if _, err := conn.Exec(ctx, insertIdentity, issuer, "sub", ownerID); err != nil {
			t.Fatalf("identity of %s: %v", issuer, err)
		}
	}
}

func TestOIDCLinkSchemaDeletesTheLinksOfAnAccount(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	if _, err := conn.Exec(ctx, insertLink, make([]byte, 32), ownerID, "web", strings.Repeat("n", 43), strings.Repeat("v", 43)); err != nil {
		t.Fatal(err)
	}

	if _, err := conn.Exec(ctx, "DELETE FROM user_account WHERE id = $1", ownerID); err != nil {
		t.Fatalf("delete account: %v", err)
	}

	if rowExists(ctx, conn, "SELECT true FROM oidc_link") {
		t.Fatal("a link in progress outlived its account")
	}
}

func TestOIDCLinkSchemaGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	expectTableGrants(t, ctx, conn, "oidc_link", map[string][]string{"area_api": {"SELECT", "INSERT", "DELETE"}})
}
