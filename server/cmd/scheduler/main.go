// Command scheduler polls the Actions at a regular interval, records the new
// occurrences and creates their runs (ADR 0005, ADR 0010). It runs as a
// single instance.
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
	"area/server/internal/scheduler"
)

func main() {
	os.Exit(run())
}

// run assembles the service and returns the process exit code.
func run() int {
	cfg, err := config.LoadScheduler(os.LookupEnv)
	if err != nil {
		// The configured level is unknown: report at the default one.
		logging.New(os.Stdout, slog.LevelInfo).Error("cannot start", slog.Any("error", err))
		return 1
	}
	logger := logging.New(os.Stdout, cfg.LogLevel)

	// docker stop sends SIGTERM, Ctrl+C sends SIGINT: a cycle cut short
	// writes nothing, and the next start reads the same items again.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)

	pool, err := database.Open(ctx, cfg.Database)
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	defer pool.Close()

	settings := scheduler.Settings{Interval: cfg.Interval, PollMargin: cfg.PollMargin, Retention: cfg.Retention}
	// The connectors service is not reachable yet: every poll fails and is
	// logged, and the cursors wait.
	s, err := scheduler.New(pool, scheduler.MissingPoller(), settings, logger)
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	if err := s.Run(ctx); err != nil {
		logger.Error("stopped on error", slog.Any("error", err))
		return 1
	}
	return 0
}
