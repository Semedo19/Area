package auth_test

import (
	"errors"
	"testing"

	"area/server/internal/auth"
	"area/server/internal/auth/authtest"
	"area/server/internal/database/databasetest"
)

// The link of an identity in PostgreSQL (migration 00022), as area_api.

func TestPostgresStoreLinksOneIdentityPerAccount(t *testing.T) {
	ctx, store := postgresStore(t)
	alice, err := store.Register(ctx, email, argonHash, link(1))
	if err != nil {
		t.Fatal(err)
	}
	bob, err := store.CreateAccountWithIdentity(ctx, identity("sub-bob", "bob@example.com"))
	if err != nil {
		t.Fatal(err)
	}

	if linked, err := store.HasIdentity(ctx, alice.ID, issuer); err != nil || linked {
		t.Fatalf("before: HasIdentity = %t, %v, want false", linked, err)
	}
	if err := store.LinkIdentity(ctx, alice.ID, identity("sub-bob", email)); !errors.Is(err, auth.ErrIdentityTaken) {
		t.Fatalf("identity of bob: got %v, want ErrIdentityTaken", err)
	}
	if err := store.LinkIdentity(ctx, alice.ID, identity("sub-1", email)); err != nil {
		t.Fatalf("LinkIdentity: %v", err)
	}
	if err := store.LinkIdentity(ctx, alice.ID, identity("sub-2", email)); !errors.Is(err, auth.ErrAccountLinked) {
		t.Fatalf("second identity: got %v, want ErrAccountLinked", err)
	}

	if linked, err := store.HasIdentity(ctx, alice.ID, issuer); err != nil || !linked {
		t.Fatalf("after: HasIdentity = %t, %v, want true", linked, err)
	}
	for subject, want := range map[string]auth.Account{"sub-1": alice, "sub-bob": bob} {
		if got, err := store.AccountByIdentity(ctx, issuer, subject); err != nil || got.ID != want.ID {
			t.Fatalf("account of %s = %v, %v, want %v", subject, got.ID, err, want.ID)
		}
	}
}

func TestPostgresStoreTakesOverAnAccountNeverConfirmed(t *testing.T) {
	ctx, api, migrator := databasetest.Open(t)
	store := auth.NewPostgresStore(api)
	registered, err := store.Register(ctx, "ALICE@example.com", argonHash, link(1))
	if err != nil {
		t.Fatal(err)
	}

	taken, err := store.CreateAccountWithIdentity(ctx, identity("sub-1", email))
	if err != nil {
		t.Fatalf("CreateAccountWithIdentity: %v", err)
	}

	if taken.ID != registered.ID || taken.Email != email {
		t.Fatalf("account = %+v, want %s with the address %s", taken, registered.ID, email)
	}
	if found, err := store.AccountByIdentity(ctx, issuer, "sub-1"); err != nil || found != taken {
		t.Fatalf("AccountByIdentity = %+v, %v, want %+v", found, err, taken)
	}
	if got, err := store.Credentials(ctx, email); err != nil || got.PasswordHash != "" || !got.Confirmed {
		t.Fatalf("Credentials = %+v, %v, want a confirmed account without password", got, err)
	}
	if err := store.ConfirmAccount(ctx, link(1).TokenHash, linkTime); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("old link: got %v, want ErrNotFound", err)
	}
	var links int
	if err := migrator.QueryRow(ctx, "SELECT count(*) FROM account_confirmation").Scan(&links); err != nil || links != 0 {
		t.Fatalf("%d links left, %v, want none", links, err)
	}
}

// The owner opens the link while the identity logs in: the confirmation wins,
// and the account keeps its password.
func TestIdentityLoginDoesNotTakeOverAnAccountBeingConfirmed(t *testing.T) {
	ctx, api, migrator := databasetest.Open(t)
	store := auth.NewPostgresStore(api)
	service := auth.NewService(store, &authtest.Mailer{}, authtest.Inline{}, discard)
	if _, err := store.Register(ctx, email, argonHash, link(1)); err != nil {
		t.Fatal(err)
	}
	confirming, err := migrator.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = confirming.Rollback(ctx) }()
	if err := auth.NewPostgresStore(confirming).ConfirmAccount(ctx, link(1).TokenHash, linkTime); err != nil {
		t.Fatal(err)
	}

	login := make(chan error, 1)
	go func() {
		_, err := service.IdentityLogin(ctx, identity("sub-1", email), "")
		login <- err
	}()
	waitForLock(t, confirming, api.PgConn().PID())
	if err := confirming.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if err := <-login; !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("got %v, want ErrEmailTaken", err)
	}
	if got, err := store.Credentials(ctx, email); err != nil || got.PasswordHash != argonHash || !got.Confirmed {
		t.Fatalf("Credentials = %+v, %v, want the confirmed account with its password", got, err)
	}
}
