package auth_test

import (
	"errors"
	"testing"

	"area/server/internal/auth"
)

// The external identities in PostgreSQL (migration 00020), as area_api.

func TestPostgresStoreCreatesAnAccountWithItsIdentity(t *testing.T) {
	ctx, store := postgresStore(t)

	created, err := store.CreateAccountWithIdentity(ctx, identity("sub-1", "Alice@Example.com"))
	if err != nil {
		t.Fatalf("CreateAccountWithIdentity: %v", err)
	}

	found, err := store.AccountByIdentity(ctx, issuer, "sub-1")
	if err != nil || found != created {
		t.Fatalf("AccountByIdentity = %+v, %v, want %+v", found, err, created)
	}
	if _, hash, err := store.Credentials(ctx, "alice@example.com"); err != nil || hash != "" {
		t.Fatalf("Credentials = %q, %v, want an account without password", hash, err)
	}
}

func TestPostgresStoreReportsAnUnknownIdentity(t *testing.T) {
	ctx, store := postgresStore(t)
	if _, err := store.CreateAccountWithIdentity(ctx, identity("sub-1", email)); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ issuer, subject string }{
		{issuer, "sub-2"},
		{"https://other.example", "sub-1"},
	} {
		if _, err := store.AccountByIdentity(ctx, tc.issuer, tc.subject); !errors.Is(err, auth.ErrNotFound) {
			t.Fatalf("(%s, %s): got %v, want ErrNotFound", tc.issuer, tc.subject, err)
		}
	}
}

func TestPostgresStoreRefusesAnIdentityTwice(t *testing.T) {
	ctx, store := postgresStore(t)
	if _, err := store.CreateAccountWithIdentity(ctx, identity("sub-1", email)); err != nil {
		t.Fatal(err)
	}

	_, err := store.CreateAccountWithIdentity(ctx, identity("sub-1", "bob@example.com"))

	if !errors.Is(err, auth.ErrIdentityTaken) {
		t.Fatalf("got %v, want ErrIdentityTaken", err)
	}
	if _, _, err := store.Credentials(ctx, "bob@example.com"); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("an account was left for the refused identity (%v)", err)
	}
}

// A taken address leaves neither an account nor an identity.
func TestPostgresStoreRefusesTheAddressOfAnotherAccount(t *testing.T) {
	ctx, store := postgresStore(t)
	if _, err := store.CreateAccount(ctx, email, argonHash); err != nil {
		t.Fatal(err)
	}

	_, err := store.CreateAccountWithIdentity(ctx, identity("sub-1", "ALICE@example.com"))

	if !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("got %v, want ErrEmailTaken", err)
	}
	if _, err := store.AccountByIdentity(ctx, issuer, "sub-1"); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("an identity was left (%v)", err)
	}
}
