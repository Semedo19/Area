package oidc_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"area/server/internal/oidc"
)

// The links in progress in PostgreSQL (migration 00022), as area_api.

func addAccount(t *testing.T, ctx context.Context, migrator *pgx.Conn, email string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := migrator.QueryRow(ctx, `INSERT INTO user_account (email) VALUES ($1) RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func saveLink(t *testing.T, ctx context.Context, store *oidc.PostgresStore, state oidc.Hash, userID uuid.UUID, expiresAt time.Time) {
	t.Helper()
	link := oidc.Link{UserID: userID, Client: oidc.ClientWeb, Nonce: nonce43, Verifier: verifier, ExpiresAt: expiresAt}
	if err := store.SaveLink(ctx, state, link); err != nil {
		t.Fatalf("SaveLink: %v", err)
	}
}

func TestPostgresStoreUsesALinkOnceForItsUser(t *testing.T) {
	ctx, store, migrator := postgresStore(t)
	alice, bob := addAccount(t, ctx, migrator, "alice@example.com"), addAccount(t, ctx, migrator, "bob@example.com")
	saveLink(t, ctx, store, oidc.Hash{1}, alice, time.Now().Add(time.Minute))

	if _, _, err := store.ConsumeLink(ctx, oidc.Hash{1}, bob, time.Now()); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("another user: got %v, want ErrInvalidState", err)
	}
	gotNonce, gotVerifier, err := store.ConsumeLink(ctx, oidc.Hash{1}, alice, time.Now())
	if err != nil || gotNonce != nonce43 || gotVerifier != verifier {
		t.Fatalf("ConsumeLink = %q, %q, %v, want the nonce and the verifier", gotNonce, gotVerifier, err)
	}
	if _, _, err := store.ConsumeLink(ctx, oidc.Hash{1}, alice, time.Now()); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("second use: got %v, want ErrInvalidState", err)
	}
}

// The callback tells a link from a login, and uses neither.
func TestPostgresStoreTellsALinkFromALogin(t *testing.T) {
	ctx, store, migrator := postgresStore(t)
	expiresAt := time.Now().Add(time.Minute)
	saveLogin(t, ctx, store, oidc.Hash{1}, oidc.ClientMobile, expiresAt)
	saveLink(t, ctx, store, oidc.Hash{2}, addAccount(t, ctx, migrator, "alice@example.com"), expiresAt)

	for state, want := range map[oidc.Hash]oidc.Flow{
		{1}: {Client: oidc.ClientMobile},
		{2}: {Client: oidc.ClientWeb, Link: true},
	} {
		if got, err := store.Flow(ctx, state, time.Now()); err != nil || got != want {
			t.Fatalf("Flow(%d) = %+v, %v, want %+v", state[0], got, err, want)
		}
		if _, err := store.Flow(ctx, state, expiresAt); !errors.Is(err, oidc.ErrInvalidState) {
			t.Fatalf("Flow(%d), expired: got %v, want ErrInvalidState", state[0], err)
		}
	}
	if _, _, err := store.ConsumeLogin(ctx, oidc.Hash{2}, oidc.Hash{}, oidc.ClientWeb, time.Now()); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("the state of a link ends a login: %v", err)
	}
}

func TestPostgresStoreDropsTheExpiredLinks(t *testing.T) {
	ctx, store, migrator := postgresStore(t)
	alice := addAccount(t, ctx, migrator, "alice@example.com")
	expiresAt := time.Now().Add(-time.Second)
	saveLink(t, ctx, store, oidc.Hash{1}, alice, expiresAt)
	if _, _, err := store.ConsumeLink(ctx, oidc.Hash{1}, alice, time.Now()); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("expired link: got %v, want ErrInvalidState", err)
	}

	saveLink(t, ctx, store, oidc.Hash{2}, alice, time.Now().Add(time.Minute))

	var left int
	if err := migrator.QueryRow(ctx, "SELECT count(*) FROM oidc_link").Scan(&left); err != nil || left != 1 {
		t.Fatalf("%d links left, %v, want the one that has not expired", left, err)
	}
}
