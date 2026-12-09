// Command connectors talks to third-party services, declares the catalogue,
// and exchanges and refreshes OAuth2 tokens. It is the only service that can
// decrypt delegated tokens (ADR 0005).
package main

import (
	"log/slog"
	"os"

	"area/server/internal/config"
	"area/server/internal/connectors"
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

	// The connectors service is the only one that calls third-party services:
	// it alone reads the timeouts of those calls (#47). An invalid value stops
	// the start-up; outbound.New builds the client from them.
	timeouts, err := config.LoadOutbound(os.LookupEnv)
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}

	// A badly declared node type stops the start-up (ADR 0012). The registry,
	// and the outbound client given to every node type, will be served once
	// the internal API of the connectors exists.
	if _, err := connectors.NewRegistry(); err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	logger.Info("outbound calls bounded",
		slog.Duration("connect_timeout", timeouts.Connect),
		slog.Duration("header_timeout", timeouts.Header),
		slog.Duration("timeout", timeouts.Total))
	return 0
}
