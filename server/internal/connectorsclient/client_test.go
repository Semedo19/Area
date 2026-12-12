package connectorsclient_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/connectorsclient"
	"area/server/internal/secret"
)

// Tokens of the three callers in these tests (ADR 0022).
const (
	apiToken       = "api-token-0000000000000000000000000000"
	schedulerToken = "scheduler-token-111111111111111111111"
	workerToken    = "worker-token-2222222222222222222222222"
)

// connectorsServer serves the real internal API of the connectors.
func connectorsServer(t *testing.T) *httptest.Server {
	t.Helper()
	callers := connectors.NewCallers(config.CallerTokens{
		API: secret.New(apiToken), Scheduler: secret.New(schedulerToken), Worker: secret.New(workerToken),
	})
	logger := slog.New(slog.DiscardHandler)
	server := httptest.NewServer(connectors.NewRouter(callers, connectors.NewServer(nil, nil, nil, logger), logger))
	t.Cleanup(server.Close)
	return server
}

func client(t *testing.T, url, token string) *connectorsclient.Client {
	t.Helper()
	c, err := connectorsclient.New(config.ConnectorsClient{URL: url + connectors.BaseURL, Token: secret.New(token)})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestClientReachesTheConnectors(t *testing.T) {
	server := connectorsServer(t)

	if err := client(t, server.URL, apiToken).Health(context.Background()); err != nil {
		t.Fatalf("Health with the token of the API: %v", err)
	}
}

func TestClientReportsARefusal(t *testing.T) {
	server := connectorsServer(t)
	tests := []struct {
		name, token, want string
	}{
		{"caller not allowed", schedulerToken, "HTTP 403 caller_not_allowed"},
		{"unknown token", "unknown-token-33333333333333333333333", "HTTP 401 unauthenticated"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := client(t, server.URL, tt.token).Health(context.Background())

			if !errors.Is(err, connectorsclient.ErrRefused) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Health() = %v, want ErrRefused with %q", err, tt.want)
			}
			if strings.Contains(err.Error(), tt.token) {
				t.Fatalf("error %q quotes the token", err)
			}
		})
	}
}

func TestClientReportsUnreachableConnectors(t *testing.T) {
	server := connectorsServer(t)
	url := server.URL
	server.Close()

	err := client(t, url, apiToken).Health(context.Background())

	if err == nil || errors.Is(err, connectorsclient.ErrRefused) || !strings.Contains(err.Error(), "reach the connectors") {
		t.Fatalf("Health() = %v, want an error that the connectors are unreachable", err)
	}
}
