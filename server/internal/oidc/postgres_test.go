package oidc_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"area/server/internal/database/databasetest"
	"area/server/internal/oidc"
)

// These tests need a real PostgreSQL: databasetest skips them without one. The
// store runs as area_api, so that they also check its grants.

var nonce43 = "nnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnnn"

func postgresStore(t *testing.T) (context.Context, *oidc.PostgresStore, *pgx.Conn) {
	t.Helper()
	ctx, api, migrator := databasetest.Open(t)
	return ctx, oidc.NewPostgresStore(api), migrator
}

func saveLogin(t *testing.T, ctx context.Context, store *oidc.PostgresStore, state oidc.Hash, client oidc.Client, expiresAt time.Time) {
	t.Helper()
	login := oidc.Login{Binding: oidc.Hash{9}, Client: client, Nonce: nonce43, Verifier: verifier, ExpiresAt: expiresAt}
	if err := store.SaveLogin(ctx, state, login); err != nil {
		t.Fatalf("SaveLogin: %v", err)
	}
}

func TestPostgresStoreReadsTheClientWithoutUsingTheLogin(t *testing.T) {
	ctx, store, _ := postgresStore(t)
	saveLogin(t, ctx, store, oidc.Hash{1}, oidc.ClientWeb, time.Now().Add(time.Minute))

	for range 2 {
		client, err := store.LoginClient(ctx, oidc.Hash{1}, time.Now())
		if err != nil || client != oidc.ClientWeb {
			t.Fatalf("LoginClient = %q, %v, want web", client, err)
		}
	}
	if _, err := store.LoginClient(ctx, oidc.Hash{2}, time.Now()); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("unknown state: got %v, want ErrInvalidState", err)
	}
}

func TestPostgresStoreUsesALoginOnceWithItsBindingAndClient(t *testing.T) {
	ctx, store, _ := postgresStore(t)
	saveLogin(t, ctx, store, oidc.Hash{1}, oidc.ClientMobile, time.Now().Add(time.Minute))

	refused := []struct {
		name    string
		binding oidc.Hash
		client  oidc.Client
	}{
		{"another binding", oidc.Hash{8}, oidc.ClientMobile},
		{"the other client", oidc.Hash{9}, oidc.ClientWeb},
	}
	for _, tc := range refused {
		if _, _, err := store.ConsumeLogin(ctx, oidc.Hash{1}, tc.binding, tc.client, time.Now()); !errors.Is(err, oidc.ErrInvalidState) {
			t.Fatalf("%s: got %v, want ErrInvalidState", tc.name, err)
		}
	}

	gotNonce, gotVerifier, err := store.ConsumeLogin(ctx, oidc.Hash{1}, oidc.Hash{9}, oidc.ClientMobile, time.Now())
	if err != nil || gotNonce != nonce43 || gotVerifier != verifier {
		t.Fatalf("ConsumeLogin = %q, %q, %v, want the nonce and the verifier: a refused completion uses nothing",
			gotNonce, gotVerifier, err)
	}
	if _, _, err := store.ConsumeLogin(ctx, oidc.Hash{1}, oidc.Hash{9}, oidc.ClientMobile, time.Now()); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("second use: got %v, want ErrInvalidState", err)
	}
}

func TestPostgresStoreRefusesAnExpiredLogin(t *testing.T) {
	ctx, store, _ := postgresStore(t)
	expiresAt := time.Now().Add(time.Minute)
	saveLogin(t, ctx, store, oidc.Hash{1}, oidc.ClientMobile, expiresAt)

	if _, err := store.LoginClient(ctx, oidc.Hash{1}, expiresAt); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("LoginClient: got %v, want ErrInvalidState", err)
	}
	if _, _, err := store.ConsumeLogin(ctx, oidc.Hash{1}, oidc.Hash{9}, oidc.ClientMobile, expiresAt); !errors.Is(err, oidc.ErrInvalidState) {
		t.Fatalf("ConsumeLogin: got %v, want ErrInvalidState", err)
	}
}

// Nobody owns a login in progress: each new one deletes the expired ones.
func TestPostgresStoreDeletesTheExpiredLogins(t *testing.T) {
	ctx, store, migrator := postgresStore(t)
	saveLogin(t, ctx, store, oidc.Hash{1}, oidc.ClientWeb, time.Now().Add(-time.Second))

	saveLogin(t, ctx, store, oidc.Hash{2}, oidc.ClientWeb, time.Now().Add(time.Minute))

	var left int
	if err := migrator.QueryRow(ctx, "SELECT count(*) FROM oidc_login").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 1 {
		t.Fatalf("%d logins left, want the one that has not expired", left)
	}
}
