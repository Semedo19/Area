// Command migrate applies the pending schema migrations, then exits: 0 when
// the schema is up to date, 1 otherwise. It runs before every other service
// of the compose, as area_migrator, the only role allowed to change the
// schema (ADR 0014, ADR 0017).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"area/server/internal/config"
	"area/server/internal/database"
	"area/server/internal/logging"
	"area/server/migrations"
)

func main() {
	os.Exit(run())
}

// run applies the migrations and returns the process exit code.
func run() int {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		// The configured level is unknown: report at the default one.
		logging.New(os.Stdout, slog.LevelInfo).Error("cannot start", slog.Any("error", err))
		return 1
	}
	logger := logging.New(os.Stdout, cfg.LogLevel)

	// docker stop sends SIGTERM: the running migration is rolled back by its
	// transaction, and the next start applies it again.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	connConfig, err := database.ConnConfig(cfg.Database)
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	applied, err := database.Migrate(ctx, connConfig, migrations.FS)
	if err != nil {
		logger.Error("migration failed", slog.Any("error", err))
		return 1
	}
	logger.Info("schema up to date", slog.Int("applied", applied))
	return 0
}
