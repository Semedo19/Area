// Command api is the only entry point for the web and mobile clients:
// accounts, workflows, administration, about.json and the OpenAPI
// description (ADR 0005).
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"area/server/internal/accountmail"
	"area/server/internal/api"
	"area/server/internal/auth"
	"area/server/internal/background"
	"area/server/internal/config"
	"area/server/internal/connectorsclient"
	"area/server/internal/database"
	"area/server/internal/health"
	"area/server/internal/logging"
	"area/server/internal/mail"
	"area/server/internal/oidc"
	"area/server/internal/runs"
	"area/server/internal/subscriptions"
	"area/server/internal/workflows"
)

// The start-up check of the connectors: long enough for both services to
// start together in the compose.
const (
	connectorsCheckDuration = 30 * time.Second
	connectorsCheckInterval = 2 * time.Second
)

// The e-mails are sent in the background (ADR 0030).
const (
	mailWorkers = 4
	// mailsWaiting bounds the e-mails that wait for a worker.
	mailsWaiting = 100
	// mailDrainTimeout is how long the API lets the last e-mails leave when
	// it stops. It adds up to the 8 s given to the requests in progress
	// (httpserver): both stay under the stop_grace_period of compose.yaml.
	mailDrainTimeout = 4 * time.Second
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == healthcheckArg {
		os.Exit(runHealthcheck(os.LookupEnv, os.Stdout))
	}
	os.Exit(run())
}

// run assembles the service and returns the process exit code.
func run() int {
	cfg, err := config.LoadAPI(os.LookupEnv)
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

	pool, err := database.Open(ctx, cfg.Database)
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	defer pool.Close()
	if cfg.WebOrigin == "" {
		logger.Warn("WEB_ORIGIN is unset: the web client can neither log in nor change data, and no account can be confirmed")
	}
	// Closed before the pool: the last tasks still use the database.
	mails := background.NewQueue(mailWorkers, mailsWaiting, logger)
	defer mails.Close(mailDrainTimeout)
	mailer := accountmail.New(mail.NewClient(cfg.SMTP), cfg.WebOrigin)
	accounts := auth.NewService(auth.NewPostgresStore(pool), mailer, mails, logger)

	connectors, err := connectorsclient.New(cfg.Connectors)
	if err != nil {
		logger.Error("cannot start", slog.Any("error", err))
		return 1
	}
	// The API serves even while the connectors do not answer: only the
	// operations that need them fail until then.
	go checkConnectors(ctx, connectors, logger)

	links := subscriptions.NewService(subscriptions.NewPostgresStore(pool), connectors, cfg.PublicURL, cfg.WebOrigin)
	flows := workflows.NewService(workflows.NewPostgresStore(pool), connectors, logger)
	history := runs.NewService(runs.NewPostgresStore(pool))

	login, oidcCheck := oidcLogin(cfg, oidc.NewPostgresStore(pool), accounts, logger)
	checks := health.NewChecker(logger,
		health.Check{Name: health.Database, Required: true, Probe: health.DatabaseProbe(pool)},
		health.Check{Name: health.Connectors, Required: true, Probe: connectors.Health},
		health.Check{Name: health.Hooks, Required: true, Probe: health.HooksProbe(pool)},
		oidcCheck,
	)

	server := api.NewServer(accounts, links, flows, history, connectors, checks, login, cfg.WebOrigin, cfg.TrustedProxies, logger)
	if err := api.Run(ctx, cfg.Port, server, logger); err != nil {
		logger.Error("stopped on error", slog.Any("error", err))
		return 1
	}
	return 0
}

// checkConnectors tells, once, whether the API reaches the connectors with its
// token (ADR 0022). It calls their health operation until it answers, for at
// most connectorsCheckDuration, then logs the outcome. A refusal ends it at
// once: the token of the API is wrong, and trying again would not change it.
func checkConnectors(ctx context.Context, client *connectorsclient.Client, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(ctx, connectorsCheckDuration)
	defer cancel()
	ticker := time.NewTicker(connectorsCheckInterval)
	defer ticker.Stop()
	var cause error
	for {
		err := client.Health(ctx)
		switch {
		case err == nil:
			logger.InfoContext(ctx, "connectors reachable")
			return
		case errors.Is(err, connectorsclient.ErrRefused):
			logger.ErrorContext(ctx, "connectors refuse the token of the API", slog.Any("error", err))
			return
		case ctx.Err() == nil || cause == nil:
			// A try cut short by the end of the check says nothing about the
			// connectors: the cause stays the one of the last complete try.
			cause = err
		}
		select {
		case <-ctx.Done():
			logger.WarnContext(ctx, "connectors not reachable", slog.Any("error", cause))
			return
		case <-ticker.C:
		}
	}
}
