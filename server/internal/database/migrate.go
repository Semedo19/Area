// Package database opens the connections to PostgreSQL and applies the
// schema migrations (ADR 0017).
package database

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// Migrate applies every pending migration found in fsys, in order, and
// returns how many it applied. Each migration runs in its own transaction,
// and a PostgreSQL lock keeps two concurrent calls from running together.
// connConfig must come from pgx.ParseConfig and connect as area_migrator.
func Migrate(ctx context.Context, connConfig *pgx.ConnConfig, fsys fs.FS) (int, error) {
	db := stdlib.OpenDB(*connConfig)
	defer func() { _ = db.Close() }() // nothing left to do if closing fails

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return 0, fmt.Errorf("create migration lock: %w", err)
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, db, fsys,
		goose.WithSessionLocker(locker))
	if err != nil {
		return 0, fmt.Errorf("load migrations: %w", err)
	}

	results, err := provider.Up(ctx)
	if err != nil {
		return 0, fmt.Errorf("apply migrations: %w", err)
	}
	return len(results), nil
}
