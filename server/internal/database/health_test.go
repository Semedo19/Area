package database

import (
	"errors"
	"testing"

	"area/server/internal/health"
)

// TestHealthProbesAsTheAPI runs the probes of GET /health as area_api, on the
// migrated schema: the API reaches the database, and reads the lease of the
// River leader with the grant of 00019 (ADR 0026).
func TestHealthProbesAsTheAPI(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	api := rolePool(t, ctx, migrator, migratorConfig, envAPIURL, "area_api")

	if err := health.DatabaseProbe(api)(ctx); err != nil {
		t.Fatalf("database probe: %v", err)
	}

	hooks := health.HooksProbe(api)
	if err := hooks(ctx); !errors.Is(err, health.ErrNoWorker) {
		t.Fatalf("hooks probe without a leader: got %v, want ErrNoWorker", err)
	}

	// The lease of a worker that stopped: it is past its end.
	_, err := migrator.Exec(ctx, `INSERT INTO river_leader (name, leader_id, elected_at, expires_at)
		VALUES ('default', 'stopped-worker', now() - interval '1 minute', now() - interval '1 second')`)
	if err != nil {
		t.Fatalf("insert an expired lease: %v", err)
	}
	if err := hooks(ctx); !errors.Is(err, health.ErrNoWorker) {
		t.Fatalf("hooks probe with an expired lease: got %v, want ErrNoWorker", err)
	}

	// A running worker renews its lease.
	if _, err := migrator.Exec(ctx, `UPDATE river_leader SET expires_at = now() + interval '10 seconds'`); err != nil {
		t.Fatalf("renew the lease: %v", err)
	}
	if err := hooks(ctx); err != nil {
		t.Fatalf("hooks probe with a valid lease: %v", err)
	}
}
