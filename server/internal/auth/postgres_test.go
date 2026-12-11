package auth_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"area/server/internal/auth"
	"area/server/internal/database"
	"area/server/migrations"
)

// These tests need a real PostgreSQL, such as the one of compose.dev.yaml,
// with the URLs of internal/database: they are skipped when one is unset.
// The store runs as area_api, so that they also check its grants.
const (
	envMigratorURL = "TEST_DATABASE_URL"
	envAPIURL      = "TEST_API_DATABASE_URL"
)

// argonHash is a well-formed hash: the database only accepts Argon2id.
const argonHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g"

func TestPostgresStoreFindsAnAccountWhateverTheCaseOfItsAddress(t *testing.T) {
	ctx, store := postgresStore(t)
	created, err := store.CreateAccount(ctx, "Alice@Example.com", argonHash)
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	account, hash, err := store.Credentials(ctx, "alice@example.COM")
	if err != nil {
		t.Fatalf("Credentials: %v", err)
	}
	if account != created || hash != argonHash {
		t.Fatalf("got %+v and %q, want %+v and the stored hash", account, hash, created)
	}
	if account.Email != "Alice@Example.com" {
		t.Fatalf("email = %q, want it kept as typed", account.Email)
	}
}

func TestPostgresStoreRefusesATakenAddressWhateverItsCase(t *testing.T) {
	ctx, store := postgresStore(t)
	if _, err := store.CreateAccount(ctx, "alice@example.com", argonHash); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	_, err := store.CreateAccount(ctx, "ALICE@example.com", argonHash)

	if !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("got %v, want ErrEmailTaken", err)
	}
}

func TestPostgresStoreReportsAnUnknownAddress(t *testing.T) {
	ctx, store := postgresStore(t)

	if _, _, err := store.Credentials(ctx, "nobody@example.com"); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestPostgresStoreRefusesAPasswordThatIsNotHashed(t *testing.T) {
	ctx, store := postgresStore(t)

	if _, err := store.CreateAccount(ctx, "alice@example.com", "correct horse battery"); err == nil {
		t.Fatal("the database accepted a password in clear")
	}
}

func TestPostgresStoreKeepsTouchesAndDeletesASession(t *testing.T) {
	ctx, store := postgresStore(t)
	account, err := store.CreateAccount(ctx, "alice@example.com", argonHash)
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	opened := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	session := auth.Session{TokenHash: auth.TokenHash{1, 2, 3}, Account: account, CreatedAt: opened, LastSeenAt: opened}

	if err := store.CreateSession(ctx, session); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	got, err := store.Session(ctx, session.TokenHash)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	if got.Account != account || !got.CreatedAt.Equal(opened) || !got.LastSeenAt.Equal(opened) {
		t.Fatalf("Session = %+v, want %+v", got, session)
	}

	used := opened.Add(2 * time.Hour)
	if err := store.TouchSession(ctx, session.TokenHash, used); err != nil {
		t.Fatalf("TouchSession: %v", err)
	}
	if got, err := store.Session(ctx, session.TokenHash); err != nil || !got.LastSeenAt.Equal(used) {
		t.Fatalf("after TouchSession: %+v, %v, want last use %v", got, err, used)
	}

	if err := store.DeleteSession(ctx, session.TokenHash); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := store.Session(ctx, session.TokenHash); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("after DeleteSession: got %v, want ErrNotFound", err)
	}
	if err := store.DeleteSession(ctx, session.TokenHash); err != nil {
		t.Fatalf("deleting an unknown session: %v", err)
	}
}

// postgresStore applies the migrations to an empty schema as area_migrator,
// and returns a store on it that connects as area_api.
func postgresStore(t *testing.T) (context.Context, *auth.PostgresStore) {
	t.Helper()
	migratorConfig := connConfigFromEnv(t, envMigratorURL)
	apiConfig := connConfigFromEnv(t, envAPIURL)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)

	schema := pgx.Identifier{fmt.Sprintf("test_auth_%d", time.Now().UnixNano())}.Sanitize()
	migrator := connect(t, ctx, migratorConfig)
	for _, sql := range []string{"CREATE SCHEMA " + schema, "GRANT USAGE ON SCHEMA " + schema + " TO area_api"} {
		if _, err := migrator.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	t.Cleanup(func() {
		// t.Context is already cancelled during cleanup: use a fresh one.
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
	apiConfig.RuntimeParams["search_path"] = schema
	return ctx, auth.NewPostgresStore(connect(t, ctx, apiConfig))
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

// connect opens a connection, closed at the end of the test.
func connect(t *testing.T, ctx context.Context, connConfig *pgx.ConnConfig) *pgx.Conn {
	t.Helper()
	conn, err := pgx.ConnectConfig(ctx, connConfig)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}
