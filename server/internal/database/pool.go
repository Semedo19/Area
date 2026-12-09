package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"area/server/internal/config"
)

// pingTimeout bounds the first exchange with PostgreSQL at startup.
const pingTimeout = 5 * time.Second

// Open returns a pool of connections for a service (ADR 0017), once
// PostgreSQL has answered: wrong settings stop the service at startup rather
// than at its first request. As in ConnConfig, the string given to pgx never
// holds the password.
func Open(ctx context.Context, db config.Database) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(connString(db))
	if err != nil {
		return nil, fmt.Errorf("parse database settings: %w", err)
	}
	poolConfig.ConnConfig.Password = db.Password.Reveal()

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("reach the database: %w", err)
	}
	return pool, nil
}
