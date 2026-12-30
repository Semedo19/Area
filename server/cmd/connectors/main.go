// Command connectors talks to third-party services, declares the catalogue,
// and exchanges and refreshes OAuth2 tokens. It is the only service that can
// decrypt delegated tokens (ADR 0005). The other services reach it through
// its internal API, each with its own token (ADR 0022).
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
	"area/server/internal/outbound"
	"area/server/internal/tokencrypt"
)

func main() {
	os.Exit(command(os.Args[1:]))
}

// command runs the service, or the task that the first argument names, and
// returns the process exit code. An unknown argument is refused: a mistyped
// rotation must not start a second service instead.
func command(args []string) int {
	switch {
	case len(args) == 0:
		return run()
	case len(args) == 1 && args[0] == rotateArg:
		return runRotation()
	default:
		logging.New(os.Stdout, slog.LevelInfo).Error("unknown arguments: the only command is " + rotateArg)
		return exitUsage
	}
}

// run assembles the service and returns the process exit code.
func run() int {
	cfg, err := config.LoadConnectors(os.LookupEnv)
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

	// A badly declared node type stops the start-up (ADR 0012).
	registry, err := connectors.NewRegistry()
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	// Without the token of the bot, the Discord nodes fail with forbidden,
	// before any call to Discord.
	if !cfg.DiscordConfigured() {
		logger.Warn("DISCORD_BOT_TOKEN is not set: the Discord nodes will fail")
	}
	// The connectors service is the only one that calls third-party services:
	// outbound.New builds the client of those calls from these timeouts (#47).
	timeouts := cfg.Outbound
	logger.Info("outbound calls bounded",
		slog.Duration("connect_timeout", timeouts.Connect),
		slog.Duration("header_timeout", timeouts.Header),
		slog.Duration("timeout", timeouts.Total))
	client := outbound.New(timeouts)

	// Only this service holds the key of the delegated tokens (ADR 0005,
	// ADR 0027). Its id, not the key, tells which key seals the tokens.
	tokens, err := newCipher(cfg, logger)
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}

	pool, err := database.Open(ctx, cfg.Database)
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	defer pool.Close()

	// The services linked through OAuth2 (ADR 0016): the OAuth App of GitHub,
	// the application of Discord, which adds its bot (ADR 0019), the app of
	// Spotify, and the client of Google for Gmail and Google Calendar.
	providers := connectors.NewProviders(cfg.GitHub, cfg.Discord, cfg.Spotify, cfg.Google)
	// The nodes call GitHub, Google and Spotify with the token of their user,
	// Discord with the token of the bot, in the server of their user (#214).
	credentials := connectors.NewCredentials(cfg.DiscordBotToken)
	server := connectors.NewServer(registry, providers, credentials, connectors.NewPostgresStore(pool, tokens), client, logger)

	if err := connectors.Run(ctx, cfg.Port, connectors.NewCallers(cfg.CallerTokens), server, logger); err != nil {
		logger.Error("stopped on error", slog.Any("error", err))
		return 1
	}
	return 0
}

// newCipher returns the cipher of the delegated tokens, with the key that is
// being replaced if there is one (ADR 0031), and logs the ids of its keys.
func newCipher(cfg config.Connectors, logger *slog.Logger) (*tokencrypt.Cipher, error) {
	current, err := tokencrypt.NewKey([]byte(cfg.TokenKey.Reveal()))
	if err != nil {
		return nil, err
	}
	tokens := tokencrypt.New(current)
	logger.Info("delegated tokens encrypted at rest", slog.String("key_id", current.ID()))
	if cfg.PreviousTokenKey.Reveal() == "" {
		return tokens, nil
	}
	previous, err := tokencrypt.NewKey([]byte(cfg.PreviousTokenKey.Reveal()))
	if err != nil {
		return nil, err
	}
	if tokens, err = tokens.WithPrevious(previous); err != nil {
		return nil, err
	}
	logger.Info("key rotation in progress: the previous key still opens the delegated tokens",
		slog.String("previous_key_id", previous.ID()))
	return tokens, nil
}
