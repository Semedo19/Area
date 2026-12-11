// Command worker executes workflow runs: condition, key paths and
// REActions (ADR 0005, ADR 0010), the latter through the connectors service.
// WORKER_MAX_RUNS sets how many runs it executes at the same time.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/connectorsclient"
	"area/server/internal/database"
	"area/server/internal/logging"
	"area/server/internal/node"
	"area/server/internal/worker"
)

func main() {
	os.Exit(run())
}

// run assembles the service and returns the process exit code.
func run() int {
	cfg, err := config.LoadWorker(os.LookupEnv)
	if err != nil {
		// The configured level is unknown: report at the default one.
		logging.New(os.Stdout, slog.LevelInfo).Error("cannot start", slog.Any("error", err))
		return 1
	}
	logger := logging.New(os.Stdout, cfg.LogLevel)

	// docker stop sends SIGTERM, Ctrl+C sends SIGINT: both let the runs in
	// progress finish.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// After the first signal, restore the default handling: a second Ctrl+C
	// kills the process instead of waiting for the runs.
	context.AfterFunc(ctx, stop)

	pool, err := database.Open(ctx, cfg.Database)
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	defer pool.Close()

	// The registry only gives the declarations of the node types: it
	// substitutes the key paths and evaluates the condition. The connectors
	// execute the REActions, with the user's delegated token (ADR 0005).
	registry, err := connectors.NewRegistry()
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	client, err := connectorsclient.New(cfg.Connectors)
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	react := func(ctx context.Context, call worker.ReactionCall) (node.Values, error) {
		return client.ExecuteReaction(ctx, connectorsclient.Reaction{
			RunID: call.RunID, NodeID: call.NodeID, UserID: call.UserID, NodeType: call.NodeType, Params: call.Params,
		})
	}
	execute := worker.NewExecutor(pool, registry, react, logger)

	if err := worker.Run(ctx, pool, cfg.MaxRuns, execute, logger); err != nil {
		logger.Error("stopped on error", slog.Any("error", err))
		return 1
	}
	return 0
}
