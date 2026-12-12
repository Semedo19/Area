package subscriptions_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"area/server/internal/database"
	"area/server/internal/subscriptions"
	"area/server/migrations"
)

// These tests need a real PostgreSQL, with the URLs of internal/database:
// they are skipped when one is unset. The store runs as area_api, so that
// they also check its grants.
const (
	envMigratorURL = "TEST_DATABASE_URL"
	envAPIURL      = "TEST_API_DATABASE_URL"
)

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

// postgresStore migrates a fresh schema, with the accounts of alice and bob,
// and returns a store connected as area_api, and the migrator connection.
func postgresStore(t *testing.T) (context.Context, *subscriptions.PostgresStore, *pgx.Conn) {
	t.Helper()
	migratorConfig := connConfigFromEnv(t, envMigratorURL)
	apiConfig := connConfigFromEnv(t, envAPIURL)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)

	schema := pgx.Identifier{fmt.Sprintf("test_subscriptions_%d", time.Now().UnixNano())}.Sanitize()
	migrator := connect(t, ctx, migratorConfig)
	for _, sql := range []string{"CREATE SCHEMA " + schema, "GRANT USAGE ON SCHEMA " + schema + " TO area_api"} {
		if _, err := migrator.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		if _, err := migrator.Exec(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop schema: %v", err)
		}
	})

	migratorConfig.RuntimeParams["search_path"] = schema
	if _, err := database.Migrate(ctx, migratorConfig, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := migrator.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{alice, bob} {
		if _, err := migrator.Exec(ctx, "INSERT INTO user_account (id, email) VALUES ($1, $2)", id, id.String()+"@example.com"); err != nil {
			t.Fatalf("create account: %v", err)
		}
	}
	apiConfig.RuntimeParams["search_path"] = schema
	return ctx, subscriptions.NewPostgresStore(connect(t, ctx, apiConfig)), migrator
}

func connConfigFromEnv(t *testing.T, key string) *pgx.ConnConfig {
	t.Helper()
	url := os.Getenv(key)
	if url == "" {
		t.Skipf("%s is unset: no database to test against", key)
	}
	connConfig, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse %s: %v", key, err)
	}
	return connConfig
}

func connect(t *testing.T, ctx context.Context, connConfig *pgx.ConnConfig) *pgx.Conn {
	t.Helper()
	conn, err := pgx.ConnectConfig(ctx, connConfig)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}
