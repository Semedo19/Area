// Package databasetest opens the test database for the tests of the stores
// and of the API. The tests of package database keep their own helpers: they
// belong to that package, which cannot import this one back.
package databasetest

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"area/server/internal/database"
	"area/server/migrations"
)

// The URLs of the test database, such as the one of compose.dev.yaml. They
// only serve the tests: the services read the DB_* variables (ADR 0017).
const (
	// envMigratorURL connects as area_migrator, the role of the migrations.
	envMigratorURL = "TEST_DATABASE_URL"
	// envAPIURL connects as area_api, the role of the API.
	envAPIURL = "TEST_API_DATABASE_URL"
)

const (
	// testTimeout bounds each test, lock waits included.
	testTimeout = 2 * time.Minute
	// cleanupTimeout bounds the removal of the schema, after the test.
	cleanupTimeout = 30 * time.Second
)

// Open applies the migrations to a fresh schema, with the given accounts. It
// returns a connection to it as area_api, so that the tests also check the
// grants of the API, and one as area_migrator, to write what the other
// services would. The schema is dropped, and the connections closed, at the
// end of the test.
//
// Open skips the test when a URL is unset, so that `go test` still passes on
// a machine without a database. The CI refuses a skipped test.
func Open(t *testing.T, accounts ...uuid.UUID) (ctx context.Context, api, migrator *pgx.Conn) {
	t.Helper()
	migratorConfig := connConfigFromEnv(t, envMigratorURL)
	apiConfig := connConfigFromEnv(t, envAPIURL)
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	t.Cleanup(cancel)

	// Random: the packages run at the same time on the same database.
	id := uuid.New()
	schema := pgx.Identifier{fmt.Sprintf("test_%x", id[:])}.Sanitize()
	migratorConfig.RuntimeParams["search_path"] = schema
	apiConfig.RuntimeParams["search_path"] = schema

	migrator = connect(t, ctx, migratorConfig)
	exec(t, ctx, migrator, "CREATE SCHEMA "+schema)
	t.Cleanup(func() {
		// t.Context is already cancelled during cleanup: use a fresh one.
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cleanupCancel()
		if _, err := migrator.Exec(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop schema: %v", err)
		}
	})
	exec(t, ctx, migrator, "GRANT USAGE ON SCHEMA "+schema+" TO area_api")

	if _, err := database.Migrate(ctx, migratorConfig, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, id := range accounts {
		exec(t, ctx, migrator, "INSERT INTO user_account (id, email) VALUES ($1, $2)", id, id.String()+"@example.com")
	}
	return ctx, connect(t, ctx, apiConfig), migrator
}

// connConfigFromEnv parses the URL held by env, or skips the test when env is
// unset. Its errors never print the URL: it holds a password.
func connConfigFromEnv(t *testing.T, env string) *pgx.ConnConfig {
	t.Helper()
	url := os.Getenv(env)
	if url == "" {
		t.Skipf("%s is unset: no database to test against", env)
	}
	connConfig, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatalf("%s is not a valid PostgreSQL URL", env)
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

func exec(t *testing.T, ctx context.Context, conn *pgx.Conn, sql string, args ...any) {
	t.Helper()
	if _, err := conn.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}
