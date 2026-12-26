package auth_test

import (
	"errors"
	"testing"
	"time"

	"area/server/internal/auth"
	"area/server/internal/database/databasetest"
)

// The confirmation of the accounts in PostgreSQL (migration 00021), as
// area_api.

// linkTime is the time of the confirmations of these tests.
var linkTime = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)

// link returns the n-th confirmation link, which expires a day after linkTime.
func link(n byte) auth.Confirmation {
	return auth.Confirmation{TokenHash: auth.TokenHash{n}, ExpiresAt: linkTime.Add(auth.ConfirmationLifetime)}
}

// registerConfirmedIn creates the account of address in store, confirmed.
func registerConfirmedIn(t *testing.T, store *auth.PostgresStore, address string) {
	t.Helper()
	if _, err := store.Register(t.Context(), address, argonHash, link(1)); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := store.ConfirmAccount(t.Context(), link(1).TokenHash, linkTime); err != nil {
		t.Fatalf("ConfirmAccount: %v", err)
	}
}

// wantPasswordToConfirm fails the test unless the link confirms, at now, the
// account of the password hash want, or no account when want is empty.
func wantPasswordToConfirm(t *testing.T, store *auth.PostgresStore, confirmation auth.Confirmation, now time.Time, want string) {
	t.Helper()
	var wantErr error
	if want == "" {
		wantErr = auth.ErrNotFound
	}
	if got, err := store.PasswordToConfirm(t.Context(), confirmation.TokenHash, now); got != want || !errors.Is(err, wantErr) {
		t.Fatalf("PasswordToConfirm = %q, %v, want %q, %v", got, err, want, wantErr)
	}
}

func TestPostgresStoreConfirmsAnAccountOnce(t *testing.T) {
	ctx, store := postgresStore(t)
	if _, err := store.Register(ctx, email, argonHash, link(1)); err != nil {
		t.Fatal(err)
	}

	if err := store.ConfirmAccount(ctx, link(2).TokenHash, linkTime); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("unknown link: got %v, want ErrNotFound", err)
	}
	if err := store.ConfirmAccount(ctx, link(1).TokenHash, link(1).ExpiresAt); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("expired link: got %v, want ErrNotFound", err)
	}
	wantPasswordToConfirm(t, store, link(2), linkTime, "")
	wantPasswordToConfirm(t, store, link(1), link(1).ExpiresAt, "")
	wantPasswordToConfirm(t, store, link(1), linkTime, argonHash)
	if err := store.ConfirmAccount(ctx, link(1).TokenHash, linkTime); err != nil {
		t.Fatalf("ConfirmAccount: %v", err)
	}
	wantPasswordToConfirm(t, store, link(1), linkTime, "")
	if got, err := store.Credentials(ctx, email); err != nil || !got.Confirmed {
		t.Fatalf("Credentials = %+v, %v, want a confirmed account", got, err)
	}
	if err := store.ConfirmAccount(ctx, link(1).TokenHash, linkTime); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("used link: got %v, want ErrNotFound", err)
	}
}

func TestPostgresStoreReplacesALink(t *testing.T) {
	ctx, store := postgresStore(t)
	if _, err := store.Register(ctx, "Alice@example.com", argonHash, link(1)); err != nil {
		t.Fatal(err)
	}

	address, err := store.ReplaceConfirmation(ctx, "alice@EXAMPLE.com", link(2))
	if err != nil || address != "Alice@example.com" {
		t.Fatalf("ReplaceConfirmation = %q, %v, want the address as registered", address, err)
	}

	if err := store.ConfirmAccount(ctx, link(1).TokenHash, linkTime); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("replaced link: got %v, want ErrNotFound", err)
	}
	if err := store.ConfirmAccount(ctx, link(2).TokenHash, linkTime); err != nil {
		t.Fatalf("new link: %v", err)
	}
	for _, address := range []string{"alice@example.com", "bob@example.com"} {
		if _, err := store.ReplaceConfirmation(ctx, address, link(3)); !errors.Is(err, auth.ErrNotFound) {
			t.Fatalf("%s, with nothing to confirm: got %v, want ErrNotFound", address, err)
		}
	}
}

func TestPostgresStoreReplacesAnAccountNeverConfirmed(t *testing.T) {
	ctx, store := postgresStore(t)
	first, err := store.Register(ctx, "alice@example.com", argonHash, link(1))
	if err != nil {
		t.Fatal(err)
	}

	otherHash := argonHash[:len(argonHash)-1] + "A"
	second, err := store.Register(ctx, "Alice@example.com", otherHash, link(2))
	if err != nil {
		t.Fatalf("second Register: %v", err)
	}

	if second.ID != first.ID || !second.CreatedAt.After(first.CreatedAt) {
		t.Fatalf("second account = %+v, want the first one, %+v, created again", second, first)
	}
	want := auth.Credentials{Account: second, PasswordHash: otherHash}
	if got, err := store.Credentials(ctx, "alice@example.com"); err != nil || got != want {
		t.Fatalf("Credentials = %+v, %v, want %+v", got, err, want)
	}
	if err := store.ConfirmAccount(ctx, link(1).TokenHash, linkTime); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("link of the first registration: got %v, want ErrNotFound", err)
	}
}

// A link opened while another registration replaces the account must not
// confirm the password of that registration.
func TestPostgresStoreRefusesALinkReplacedMeanwhile(t *testing.T) {
	ctx, api, migrator := databasetest.Open(t)
	store := auth.NewPostgresStore(api)
	if _, err := store.Register(ctx, email, argonHash, link(1)); err != nil {
		t.Fatal(err)
	}
	replacing, err := migrator.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = replacing.Rollback(ctx) }()
	if _, err := auth.NewPostgresStore(replacing).Register(ctx, email, argonHash, link(2)); err != nil {
		t.Fatal(err)
	}

	confirmed := make(chan error, 1)
	go func() { confirmed <- store.ConfirmAccount(ctx, link(1).TokenHash, linkTime) }()
	waitForLock(t, replacing, api.PgConn().PID())
	if err := replacing.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if err := <-confirmed; !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
	if got, err := store.Credentials(ctx, email); err != nil || got.Confirmed {
		t.Fatalf("Credentials = %+v, %v, want an account still to confirm", got, err)
	}
}
