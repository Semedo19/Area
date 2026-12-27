package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/database"
	"area/server/internal/logging"
)

// rotateArg is the argument that rotates the key of the delegated tokens
// instead of running the service: `connectors rotate-token-key` (ADR 0031).
// It is a command of this binary, not of its own: only the connectors service
// receives the keys (ADR 0005).
const rotateArg = "rotate-token-key"

// exitUsage is the exit code of a command line that is not understood.
const exitUsage = 2

// runRotation is `connectors rotate-token-key`: it reads the environment of
// the service, seals every stored token with TOKEN_ENCRYPTION_KEY, and
// returns the process exit code. The service keeps running meanwhile.
func runRotation() int {
	cfg, err := config.LoadConnectors(os.LookupEnv)
	if err != nil {
		logging.New(os.Stdout, slog.LevelInfo).Error("cannot rotate the key", slog.Any("error", err))
		return 1
	}
	logger := logging.New(os.Stdout, cfg.LogLevel)
	// Interrupted, it stops between two subscriptions, and can be run again.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tokens, err := newCipher(cfg, logger)
	if err != nil {
		logger.Error("cannot rotate the key", slog.Any("error", err))
		return 1
	}
	pool, err := database.Open(ctx, cfg.Database)
	if err != nil {
		logger.Error("cannot rotate the key", slog.Any("error", err))
		return 1
	}
	defer pool.Close()

	done, err := connectors.NewPostgresStore(pool, tokens).RotateKey(ctx)
	return reportRotation(done, err, logger)
}

// reportRotation logs the outcome of a rotation and returns the exit code: 0
// only when no stored token needs the previous key any more. Its attributes
// avoid the word token, whose values the logger masks (ADR 0015).
func reportRotation(done connectors.Rotation, err error, logger *slog.Logger) int {
	counts := []any{slog.Int("resealed", done.Resealed), slog.Int("altered", done.Altered)}
	if err != nil {
		logger.Error("key rotation stopped: run it again, and keep the previous key until it succeeds",
			append(counts, slog.Any("error", err))...)
		return 1
	}
	if done.Altered > 0 {
		logger.Warn("altered tokens erased: their subscriptions wait for a new link", slog.Int("altered", done.Altered))
	}
	if done.Remaining > 0 {
		logger.Error("key rotation incomplete: some subscriptions need a key that is not the current one",
			append(counts, slog.Int("remaining", done.Remaining), slog.String("remaining_key_ids", done.RemainingKeys))...)
		return 1
	}
	logger.Info("key rotation complete: the previous key can be withdrawn", append(counts, slog.Int("remaining", 0))...)
	return 0
}
