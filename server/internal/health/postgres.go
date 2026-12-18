package health

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Rower runs a query that returns one row: a *pgxpool.Pool in the service, a
// *pgx.Conn in tests.
type Rower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// DatabaseProbe checks that the database answers a trivial query.
//
// In the service, db is the pool of the API's own requests. When they hold
// all its connections, the probe waits for one and may time out while
// PostgreSQL is fine: the API cannot serve then either. The same goes for
// HooksProbe.
func DatabaseProbe(db Rower) Probe {
	return func(ctx context.Context) error {
		var one int
		if err := db.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
			return fmt.Errorf("query the database: %w", err)
		}
		return nil
	}
}

// HooksProbe checks that at least one worker runs: River renews the lease of
// its leader while a worker runs, so a lease still valid means that runs are
// being executed (ADR 0026). It needs SELECT on river_leader (00019).
func HooksProbe(db Rower) Probe {
	return func(ctx context.Context) error {
		var leased bool
		err := db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM river_leader WHERE expires_at > now())").Scan(&leased)
		if err != nil {
			return fmt.Errorf("read the River leader: %w", err)
		}
		if !leased {
			return ErrNoWorker
		}
		return nil
	}
}
