package auth_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"area/server/internal/auth"
	"area/server/internal/auth/authtest"
	"area/server/internal/database/databasetest"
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
	if got, err := store.Credentials(ctx, "alice@example.com"); err != nil || got.PasswordHash != "" || !got.Confirmed {
		t.Fatalf("Credentials = %+v, %v, want a confirmed account without password", got, err)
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
	if _, err := store.Credentials(ctx, "bob@example.com"); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("an account was left for the refused identity (%v)", err)
	}
}

// A taken address leaves neither an account nor an identity.
func TestPostgresStoreRefusesTheAddressOfAnotherAccount(t *testing.T) {
	ctx, store := postgresStore(t)
	if _, err := store.Register(ctx, email, argonHash, link(1)); err != nil {
		t.Fatal(err)
	}
	if err := store.ConfirmAccount(ctx, link(1).TokenHash, linkTime); err != nil {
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

// Two first logins of one identity carry the same address. The second waits
// for the first to commit, then fails on the address, not on the identity: it
// still joins the account of the first.
func TestIdentityLoginJoinsTheAccountOfAConcurrentFirstLogin(t *testing.T) {
	ctx, api, migrator := databasetest.Open(t)
	service := auth.NewService(auth.NewPostgresStore(api), &authtest.Mailer{}, authtest.Inline{}, discard)

	// The first login, still in progress: its account is not committed yet.
	first, err := migrator.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Rollback(ctx) }()
	var account uuid.UUID
	if err := first.QueryRow(ctx,
		`WITH account AS (INSERT INTO user_account (email, confirmed_at) VALUES ($3, now()) RETURNING id)
		 INSERT INTO user_identity (issuer, subject, user_id) SELECT $1, $2, id FROM account RETURNING user_id`,
		issuer, "sub-1", email,
	).Scan(&account); err != nil {
		t.Fatal(err)
	}

	type result struct {
		token string
		err   error
	}
	second := make(chan result, 1)
	go func() {
		token, err := service.IdentityLogin(ctx, identity("sub-1", email), "")
		second <- result{token, err}
	}()
	waitForLock(t, first, api.PgConn().PID())
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	got := <-second
	if got.err != nil {
		t.Fatalf("IdentityLogin: %v", got.err)
	}
	if a := sessionAccount(t, service, got.token); a.ID != account {
		t.Fatalf("session on account %s, want %s", a.ID, account)
	}
}

// waitForLock returns once the backend pid waits for a lock, as read by tx.
func waitForLock(t *testing.T, tx pgx.Tx, pid uint32) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var waiting bool
		if err := tx.QueryRow(t.Context(),
			`SELECT EXISTS (SELECT 1 FROM pg_locks WHERE pid = $1 AND NOT granted)`, int64(pid),
		).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the second login never waited for the first")
}
