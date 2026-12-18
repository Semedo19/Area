package health_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"area/server/internal/health"
)

// A stopped database: nothing listens on its port. The pool of the API is
// already open, so the probe meets the refusal at its query, as in the
// demonstration of SYS-HEALTH where the database container is stopped.
func TestDatabaseProbeFailsWhenTheDatabaseIsStopped(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://area_api@127.0.0.1:1/area?connect_timeout=1")
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	checker := health.NewChecker(quiet,
		health.Check{Name: health.Database, Required: true, Probe: health.DatabaseProbe(pool)},
		health.Check{Name: health.Hooks, Required: true, Probe: health.HooksProbe(pool)},
	)

	start := time.Now()
	results, healthy := checker.Run(t.Context())

	if healthy {
		t.Fatal("healthy = true, want false with the database stopped")
	}
	for _, result := range results {
		if result.State != health.StateFailing || result.Failure == "" {
			t.Errorf("%s = %+v, want failing", result.Name, result)
		}
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Run took %v, want less than a second", elapsed)
	}
}
