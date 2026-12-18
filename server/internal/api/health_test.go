package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"area/server/internal/api"
	"area/server/internal/auth"
	"area/server/internal/auth/authtest"
	"area/server/internal/health"
	"area/server/internal/logging"
	"area/server/internal/runs"
	"area/server/internal/runs/runstest"
	"area/server/internal/subscriptions"
	"area/server/internal/subscriptions/subscriptionstest"
	"area/server/internal/workflows"
	"area/server/internal/workflows/workflowstest"
)

// fakeHealth stands in for the checks of the dependencies.
type fakeHealth struct {
	results []health.Result
	healthy bool
}

func (f *fakeHealth) Run(context.Context) ([]health.Result, bool) { return f.results, f.healthy }

// serveHealth answers GET /api/health with the checks of checker, without a
// session.
func serveHealth(t *testing.T, checker api.Health) *httptest.ResponseRecorder {
	t.Helper()
	discard := slog.New(slog.DiscardHandler)
	accounts := auth.NewService(authtest.NewStore(), discard)
	links := subscriptions.NewService(subscriptionstest.NewStore(), &fakeLinker{}, publicURL, webOrigin)
	flows := workflows.NewService(workflowstest.NewStore(), &fakeCatalogue{}, discard)
	server := api.NewServer(accounts, links, flows, runs.NewService(runstest.NewStore()), &fakeAbout{}, checker, webOrigin, discard)
	router := api.NewRouter(logging.New(io.Discard, slog.LevelInfo), server)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil))
	return recorder
}

type healthBody struct {
	Dependencies []struct {
		Name       string `json:"name"`
		State      string `json:"state"`
		Required   bool   `json:"required"`
		DurationMs int    `json:"duration_ms"`
		Failure    string `json:"failure"`
	} `json:"dependencies"`
}

func decodeHealth(t *testing.T, recorder *httptest.ResponseRecorder) healthBody {
	t.Helper()
	var body healthBody
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not a Health: %q: %v", recorder.Body.String(), err)
	}
	return body
}

// quiet drops the logs of the checks.
var quiet = slog.New(slog.DiscardHandler)

func ok(context.Context) error { return nil }

func TestHealthIsOKWhenEveryRequiredDependencyIsFine(t *testing.T) {
	checker := health.NewChecker(quiet,
		health.Check{Name: health.Database, Required: true, Probe: ok},
		health.Check{Name: health.Connectors, Required: true, Probe: ok},
		health.Check{Name: health.Hooks, Required: true, Probe: ok},
		health.Check{Name: health.OIDC},
	)

	recorder := serveHealth(t, checker)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body)
	}
	body := decodeHealth(t, recorder)
	var names []string
	for _, d := range body.Dependencies {
		names = append(names, d.Name+"="+d.State)
	}
	if got := strings.Join(names, ","); got != "database=ok,connectors=ok,hooks=ok,oidc=not_configured" {
		t.Fatalf("dependencies = %s, want the four in order", got)
	}
}

// The evaluator stops the database: the answer is 503 and names it. The
// error of pgx holds the address and the user of the database: none of it
// reaches the public answer.
func TestHealthNamesTheStoppedDatabaseWithoutItsError(t *testing.T) {
	cause := errors.New(`failed to connect to user=area_api database=area: 172.18.0.2:5432 (db): dial error: connection refused password=s3cr3t`)
	checker := health.NewChecker(quiet,
		health.Check{Name: health.Database, Required: true, Probe: func(context.Context) error { return cause }},
		health.Check{Name: health.Connectors, Required: true, Probe: ok},
		health.Check{Name: health.Hooks, Required: true, Probe: ok},
		health.Check{Name: health.OIDC},
	)

	recorder := serveHealth(t, checker)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
	body := decodeHealth(t, recorder)
	if len(body.Dependencies) != 4 {
		t.Fatalf("got %d dependencies, want the four of the contract: %s", len(body.Dependencies), recorder.Body)
	}
	database := body.Dependencies[0]
	if database.Name != "database" || database.State != "failing" || database.Failure != "unreachable" || !database.Required {
		t.Fatalf("database = %+v, want failing, unreachable, required", database)
	}
	for _, leak := range []string{"area_api", "172.18.0.2", "5432", "s3cr3t", "password", "connection refused"} {
		if strings.Contains(recorder.Body.String(), leak) {
			t.Errorf("the answer holds %q: %s", leak, recorder.Body)
		}
	}
}

func TestHealthOmitsTheFailureOfAHealthyDependency(t *testing.T) {
	recorder := serveHealth(t, health.NewChecker(quiet, health.Check{Name: health.Database, Required: true, Probe: ok}))

	if strings.Contains(recorder.Body.String(), "failure") {
		t.Fatalf("body = %s, want no failure field for a dependency that is fine", recorder.Body)
	}
}
