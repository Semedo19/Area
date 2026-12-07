// Command api is the only entry point for the web and mobile clients:
// accounts, workflows, administration, about.json and the OpenAPI
// description (ADR 0005).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"area/server/internal/api"
	"area/server/internal/config"
	"area/server/internal/logging"
)

func main() {
	os.Exit(run())
}

// run assembles the service and returns the process exit code.
func run() int {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		// The configured level is unknown: report at the default one.
		logging.New(os.Stdout, slog.LevelInfo).Error("cannot start", slog.Any("error", err))
		return 1
	}
	logger := logging.New(os.Stdout, cfg.LogLevel)

	// docker stop sends SIGTERM, Ctrl+C sends SIGINT: both shut down gracefully.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// After the first signal, restore the default handling: a second Ctrl+C
	// kills the process instead of waiting for the shutdown.
	context.AfterFunc(ctx, stop)

	if err := api.Run(ctx, cfg, logger); err != nil {
		logger.Error("stopped on error", slog.Any("error", err))
		return 1
	}
	return 0
}
