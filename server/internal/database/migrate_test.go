package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// These tests need a real PostgreSQL, such as the one of compose.dev.yaml.
// They are skipped when the variables below are unset, so that `go test`
// still passes on a machine without a database. The URLs only serve the
// tests: the services read the DB_* variables (ADR 0017).
const (
	// envMigratorURL connects as area_migrator, the role of the migrations.
	envMigratorURL = "TEST_DATABASE_URL"
	// envAPIURL connects as area_api, a service role that must not migrate.
	envAPIURL = "TEST_API_DATABASE_URL"
	// The other service roles, for the tests of the work queue.
	envSchedulerURL  = "TEST_SCHEDULER_DATABASE_URL"
	envWorkerURL     = "TEST_WORKER_DATABASE_URL"
	envConnectorsURL = "TEST_CONNECTORS_DATABASE_URL"
)

// insufficientPrivilege is the PostgreSQL error code for "permission denied".
const insufficientPrivilege = "42501"

// testTimeout bounds each test, lock waits included.
const testTimeout = 2 * time.Minute

var (
	okMigrations     = os.DirFS("testdata/ok")
	brokenMigrations = os.DirFS("testdata/broken")
	slowMigrations   = os.DirFS("testdata/slow")
)

func TestMigrateAppliesOnceThenNothing(t *testing.T) {
	ctx, connConfig := isolatedSchema(t)

	applied, err := Migrate(ctx, connConfig, okMigrations)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if applied != 1 {
		t.Fatalf("first run applied %d migrations, want 1", applied)
	}

	applied, err = Migrate(ctx, connConfig, okMigrations)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if applied != 0 {
		t.Fatalf("second run applied %d migrations, want 0", applied)
	}

	// The migration also holds a {{ … }} comment: reaching this point shows
	// that goose runs no template engine on the SQL (ADR 0017).
	if !tableExists(t, ctx, connConfig, "probe") {
		t.Fatal("table probe is missing after the migration")
	}
}

func TestMigrateRollsBackAFailedMigration(t *testing.T) {
	ctx, connConfig := isolatedSchema(t)

	for run := 1; run <= 2; run++ {
		if _, err := Migrate(ctx, connConfig, brokenMigrations); err == nil {
			t.Fatalf("run %d: got no error from a broken migration", run)
		}
		// The first statement of the migration succeeded, the second failed:
		// the transaction must have undone the first one as well.
		if tableExists(t, ctx, connConfig, "probe_broken") {
			t.Fatalf("run %d: table probe_broken exists, the failed migration was not rolled back", run)
		}
		if n := appliedVersions(t, ctx, connConfig); n != 0 {
			t.Fatalf("run %d: %d migration versions recorded, want 0", run, n)
		}
	}
}

func TestMigrateConcurrentRunsApplyOnce(t *testing.T) {
	ctx, connConfig := isolatedSchema(t)

	const runs = 2
	var (
		wg      sync.WaitGroup
		applied [runs]int
		errs    [runs]error
	)
	for i := range runs {
		wg.Go(func() {
			applied[i], errs[i] = Migrate(ctx, connConfig, slowMigrations)
		})
	}
	wg.Wait()

	// The migration sleeps inside its transaction, so the runs overlap.
	// Without the lock, they would all try to apply it and all but one fail.
	if err := errors.Join(errs[:]...); err != nil {
		t.Fatalf("concurrent runs: %v", err)
	}
	if total := sum(applied[:]); total != 1 {
		t.Fatalf("concurrent runs applied %d migrations in total, want 1", total)
	}
}

func sum(values []int) int {
	total := 0
	for _, v := range values {
		total += v
	}
	return total
}

func TestMigrateRefusedToAServiceRole(t *testing.T) {
	connConfig := connConfigFromEnv(t, envAPIURL)
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()

	_, err := Migrate(ctx, connConfig, okMigrations)

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != insufficientPrivilege {
		t.Fatalf("got error %v, want PostgreSQL error %s (permission denied)", err, insufficientPrivilege)
	}
}

func TestMigrateErrorHidesThePassword(t *testing.T) {
	realPassword := connConfigFromEnv(t, envMigratorURL).Password
	connConfig := connConfigFromEnv(t, envMigratorURL)
	connConfig.Password = "wrong-password-7f3c9a"
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()

	_, err := Migrate(ctx, connConfig, okMigrations)
	if err == nil {
		t.Fatal("got no error with a wrong password")
	}
	// The error ends up in the logs of cmd/migrate: it must name neither the
	// password it tried nor the real one.
	for _, password := range []string{connConfig.Password, realPassword} {
		if strings.Contains(err.Error(), password) {
			t.Fatal("the error message contains a password")
		}
	}
}

// connConfigFromEnv parses the URL held by env, or skips the test when env
// is unset. Its errors never print the URL: it holds a password.
func connConfigFromEnv(t *testing.T, env string) *pgx.ConnConfig {
	t.Helper()
	raw := os.Getenv(env)
	if raw == "" {
		t.Skipf("%s is unset: no database to test", env)
	}
	connConfig, err := pgx.ParseConfig(raw)
	if err != nil {
		t.Fatalf("%s is not a valid PostgreSQL URL", env)
	}
	return connConfig
}

// isolatedSchema creates an empty schema as area_migrator, drops it at the
// end of the test, and returns a configuration whose search_path points to
// it. Every test thus starts from an empty database without being allowed
// to create one (ADR 0014).
func isolatedSchema(t *testing.T) (context.Context, *pgx.ConnConfig) {
	t.Helper()
	base := connConfigFromEnv(t, envMigratorURL)
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	t.Cleanup(cancel)

	schema := pgx.Identifier{fmt.Sprintf("test_%d", time.Now().UnixNano())}.Sanitize()
	exec(t, ctx, base, "CREATE SCHEMA "+schema)
	t.Cleanup(func() {
		// t.Context is already cancelled during cleanup: use a fresh one.
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		exec(t, cleanupCtx, base, "DROP SCHEMA "+schema+" CASCADE")
	})

	connConfig := base.Copy()
	connConfig.RuntimeParams["search_path"] = schema
	return ctx, connConfig
}

func exec(t *testing.T, ctx context.Context, connConfig *pgx.ConnConfig, sql string) {
	t.Helper()
	conn, err := pgx.ConnectConfig(ctx, connConfig)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func tableExists(t *testing.T, ctx context.Context, connConfig *pgx.ConnConfig, table string) bool {
	t.Helper()
	var exists bool
	queryRow(t, ctx, connConfig, "SELECT to_regclass($1) IS NOT NULL", []any{table}, &exists)
	return exists
}

// appliedVersions counts the migrations recorded by goose, version 0 (the
// creation of its own table) excluded.
func appliedVersions(t *testing.T, ctx context.Context, connConfig *pgx.ConnConfig) int {
	t.Helper()
	if !tableExists(t, ctx, connConfig, "goose_db_version") {
		return 0
	}
	var n int
	queryRow(t, ctx, connConfig, "SELECT count(*) FROM goose_db_version WHERE version_id > 0", nil, &n)
	return n
}

func queryRow(t *testing.T, ctx context.Context, connConfig *pgx.ConnConfig, sql string, args []any, dest any) {
	t.Helper()
	conn, err := pgx.ConnectConfig(ctx, connConfig)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if err := conn.QueryRow(ctx, sql, args...).Scan(dest); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}
