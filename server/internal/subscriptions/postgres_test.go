package subscriptions_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"area/server/internal/database/databasetest"
	"area/server/internal/subscriptions"
)

// These tests need a real PostgreSQL: databasetest skips them without one. The
// store runs as area_api, so that they also check its grants.

var verifier = strings.Repeat("v", 43)

func TestPostgresStoreUsesAStateOnce(t *testing.T) {
	ctx, store, _ := postgresStore(t)
	hash := subscriptions.StateHash{1}
	state := subscriptions.State{UserID: alice, Service: "github", Client: subscriptions.ClientWeb, Verifier: verifier,
		ExpiresAt: time.Now().Add(time.Minute)}
	if err := store.SaveState(ctx, hash, state); err != nil {
		t.Fatalf("SaveState: %v", err)
	}

	client, err := store.StateClient(ctx, hash, "github", time.Now())
	if err != nil || client != subscriptions.ClientWeb {
		t.Fatalf("StateClient() = %q, %v, want web", client, err)
	}
	if _, err := store.ConsumeState(ctx, hash, bob, "github", time.Now()); !errors.Is(err, subscriptions.ErrInvalidState) {
		t.Fatalf("ConsumeState by another user: got %v, want ErrInvalidState", err)
	}
	got, err := store.ConsumeState(ctx, hash, alice, "github", time.Now())
	if err != nil || got != verifier {
		t.Fatalf("ConsumeState() = %q, %v, want the verifier", got, err)
	}

	if _, err := store.ConsumeState(ctx, hash, alice, "github", time.Now()); !errors.Is(err, subscriptions.ErrInvalidState) {
		t.Fatalf("second ConsumeState: got %v, want ErrInvalidState", err)
	}
	if _, err := store.StateClient(ctx, hash, "github", time.Now()); !errors.Is(err, subscriptions.ErrInvalidState) {
		t.Fatalf("StateClient of a used state: got %v, want ErrInvalidState", err)
	}
}

func TestPostgresStoreRefusesAnExpiredState(t *testing.T) {
	ctx, store, _ := postgresStore(t)
	hash := subscriptions.StateHash{2}
	expiresAt := time.Now().Add(time.Minute)
	state := subscriptions.State{UserID: alice, Service: "github", Client: subscriptions.ClientMobile, Verifier: verifier, ExpiresAt: expiresAt}
	if err := store.SaveState(ctx, hash, state); err != nil {
		t.Fatalf("SaveState: %v", err)
	}

	if _, err := store.StateClient(ctx, hash, "github", expiresAt); !errors.Is(err, subscriptions.ErrInvalidState) {
		t.Fatalf("StateClient at the expiry: got %v, want ErrInvalidState", err)
	}
	if _, err := store.ConsumeState(ctx, hash, alice, "github", expiresAt); !errors.Is(err, subscriptions.ErrInvalidState) {
		t.Fatalf("ConsumeState at the expiry: got %v, want ErrInvalidState", err)
	}
}

func TestPostgresStoreDeletesTheExpiredStatesOfTheUser(t *testing.T) {
	ctx, store, migrator := postgresStore(t)
	expired := subscriptions.State{UserID: alice, Service: "github", Client: subscriptions.ClientWeb, Verifier: verifier,
		ExpiresAt: time.Now().Add(-time.Minute)}
	if err := store.SaveState(ctx, subscriptions.StateHash{3}, expired); err != nil {
		t.Fatalf("SaveState: %v", err)
	}
	ofBob := expired
	ofBob.UserID = bob
	if err := store.SaveState(ctx, subscriptions.StateHash{4}, ofBob); err != nil {
		t.Fatalf("SaveState: %v", err)
	}

	fresh := expired
	fresh.ExpiresAt = time.Now().Add(time.Minute)
	if err := store.SaveState(ctx, subscriptions.StateHash{5}, fresh); err != nil {
		t.Fatalf("SaveState: %v", err)
	}

	var left int
	if err := migrator.QueryRow(ctx, "SELECT count(*) FROM oauth_state").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 2 {
		t.Fatalf("%d states left, want 2: the fresh one of alice, and the expired one of bob", left)
	}
}

func TestPostgresStoreListsTheSubscriptionsOfTheUser(t *testing.T) {
	ctx, store, migrator := postgresStore(t)
	for _, row := range []struct {
		user           uuid.UUID
		service, state string
	}{{alice, "github", "active"}, {alice, "discord", "needs_reconnect"}, {bob, "gmail", "active"}} {
		_, err := migrator.Exec(ctx, "INSERT INTO subscription (user_id, service, state) VALUES ($1, $2, $3)",
			row.user, row.service, row.state)
		if err != nil {
			t.Fatalf("insert a subscription: %v", err)
		}
	}

	got, err := store.List(ctx, alice)

	want := []subscriptions.Subscription{{Service: "discord", State: "needs_reconnect"}, {Service: "github", State: "active"}}
	if err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("List() = %v, %v, want %v", got, err, want)
	}
}

// postgresStore returns a store on a fresh schema of the test database, as
// area_api, with the accounts alice and bob, and the migrator connection.
func postgresStore(t *testing.T) (context.Context, *subscriptions.PostgresStore, *pgx.Conn) {
	t.Helper()
	ctx, api, migrator := databasetest.Open(t, alice, bob)
	return ctx, subscriptions.NewPostgresStore(api), migrator
}
