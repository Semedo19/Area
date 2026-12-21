package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"area/server/internal/config"
)

// healthcheckArg is the argument that runs the healthcheck of the compose
// instead of the service: `api healthcheck`. The image has no shell and no
// HTTP client, so the binary calls its own endpoint.
const healthcheckArg = "healthcheck"

// healthcheckTimeout bounds the call. GET /health answers within a second
// (ADR 0026), and the compose gives up at the timeout of its healthcheck,
// 3 s, above this one: the compose reads our answer, not its own timeout.
const healthcheckTimeout = 2 * time.Second

// healthcheckURL is GET /api/health on this container, at the port of the API.
func healthcheckURL(lookup config.LookupFunc) (string, error) {
	port, err := config.LoadPort(lookup)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("http://127.0.0.1:%d/api/health", port), nil
}

// healthcheck calls url and returns the exit code of the healthcheck of the
// compose: 0 when the API answers 200 or 503, 1 otherwise. A 503 only names
// a failing dependency: the compose checks that the API serves, not that the
// services it depends on are up (ADR 0026), else a third-party outage or a
// machine without Internet would fail docker compose up --wait. What it
// writes ends in docker inspect, where the evaluator can read it.
func healthcheck(ctx context.Context, url string, timeout time.Duration, out io.Writer) int {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		say(out, "health check: %v\n", err)
		return 1
	}
	// Not the client of internal/outbound: it is for third-party services,
	// with timeouts read from the whole configuration of the service, which
	// the healthcheck does not load. One call, bounded here.
	client := &http.Client{Timeout: timeout}
	response, err := client.Do(request)
	if err != nil {
		say(out, "health check: the API does not answer: %v\n", err)
		return 1
	}
	_ = response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		say(out, "health check: the API answered 200, every required dependency is fine\n")
		return 0
	case http.StatusServiceUnavailable:
		say(out, "health check: the API answered 503, a dependency fails: see GET /api/health\n")
		return 0
	default:
		say(out, "health check: the API answered %d\n", response.StatusCode)
		return 1
	}
}

// runHealthcheck is `api healthcheck`.
func runHealthcheck(lookup config.LookupFunc, out io.Writer) int {
	url, err := healthcheckURL(lookup)
	if err != nil {
		say(out, "health check: %v\n", err)
		return 1
	}
	return healthcheck(context.Background(), url, healthcheckTimeout, out)
}

// say writes a line of the healthcheck. Docker keeps it for docker inspect; a
// write that fails changes nothing to the exit code, which the compose reads.
func say(out io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(out, format, args...)
}
