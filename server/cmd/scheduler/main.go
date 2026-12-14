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
	"time"

	"area/server/internal/config"
	"area/server/internal/connectorsclient"
	"area/server/internal/database"
	"area/server/internal/logging"
	"area/server/internal/node"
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

	client, err := connectorsclient.New(cfg.Connectors)
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	// The connectors poll each Action with the token of the owner of its
	// watch (#230).
	poll := func(ctx context.Context, w scheduler.Watch, since time.Time) (node.PollResult, error) {
		return client.PollAction(ctx, connectorsclient.Poll{
			WatchID: w.ID, UserID: w.UserID, NodeType: w.Action, Params: w.Params, Since: since,
		})
	}

	settings := scheduler.Settings{Interval: cfg.Interval, PollMargin: cfg.PollMargin, Retention: cfg.Retention}
	s, err := scheduler.New(pool, poll, settings, logger)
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
