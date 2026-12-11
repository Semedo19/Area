package connectors_test

import (
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"unicode"

	"github.com/getkin/kin-openapi/openapi3"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/secret"
)

// Tokens of the three callers in these tests (ADR 0022).
const (
	apiToken       = "api-token-0000000000000000000000000000"
	schedulerToken = "scheduler-token-111111111111111111111"
	workerToken    = "worker-token-2222222222222222222222222"
)

func testRouter() http.Handler {
	callers := connectors.NewCallers(config.CallerTokens{
		API: secret.New(apiToken), Scheduler: secret.New(schedulerToken), Worker: secret.New(workerToken),
	})
	return connectors.NewRouter(callers, slog.New(slog.DiscardHandler))
}

// getHealth calls GET /internal/health with the Authorization header, if any.
func getHealth(t *testing.T, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/internal/health", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	testRouter().ServeHTTP(rec, req)
	return rec
}

func TestInternalAPIAnswersAllowedCallers(t *testing.T) {
	// The scheme name is case-insensitive.
	for _, authorization := range []string{"Bearer " + apiToken, "bearer " + apiToken} {
		rec := getHealth(t, authorization)

		var body connectorsapi.Health
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Status != connectorsapi.Ok {
			t.Fatalf("%q: got %d %s, want 200 with status ok", authorization[:7], rec.Code, rec.Body)
		}
	}
}

func TestInternalAPIRefusesUnknownCallers(t *testing.T) {
	tests := []struct {
		name          string
		authorization string
	}{
		{"no header", ""},
		{"empty token", "Bearer "},
		{"unknown token", "Bearer " + "unknown-token-33333333333333333333333"},
		{"a known token with more after it", "Bearer " + apiToken + "x"},
		{"the start of a known token", "Bearer " + apiToken[:20]},
		{"a known token in another scheme", "Basic " + apiToken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantError(t, getHealth(t, tt.authorization), http.StatusUnauthorized, connectorsapi.InternalErrorCodeUnauthenticated)
		})
	}
}

func TestInternalAPIRefusesCallersNotAllowed(t *testing.T) {
	for _, token := range []string{schedulerToken, workerToken} {
		wantError(t, getHealth(t, "Bearer "+token), http.StatusForbidden, connectorsapi.InternalErrorCodeCallerNotAllowed)
	}
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code connectorsapi.InternalErrorCode) {
	t.Helper()
	var body connectorsapi.InternalError
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Code != code {
		t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, status, code)
	}
}

// TestInternalAPIAllowedCallersAreTheContractOnes checks that the server lets
// through, for each operation, exactly the callers of its x-callers in the
// contract, and that each one is a known caller.
func TestInternalAPIAllowedCallersAreTheContractOnes(t *testing.T) {
	contract, err := openapi3.NewLoader().LoadFromFile("../../contracts/connectors.yaml")
	if err != nil {
		t.Fatalf("load the contract: %v", err)
	}
	known := []connectors.Caller{connectors.CallerAPI, connectors.CallerScheduler, connectors.CallerWorker}
	want := map[string][]connectors.Caller{}
	for _, path := range contract.Paths.Map() {
		for _, operation := range path.Operations() {
			list, ok := operation.Extensions["x-callers"].([]any)
			if !ok || len(list) == 0 {
				t.Fatalf("operation %s declares no x-callers", operation.OperationID)
			}
			var callers []connectors.Caller
			for _, item := range list {
				name, _ := item.(string)
				if !slices.Contains(known, connectors.Caller(name)) {
					t.Fatalf("operation %s: unknown caller %v", operation.OperationID, item)
				}
				callers = append(callers, connectors.Caller(name))
			}
			slices.Sort(callers)
			want[goName(operation.OperationID)] = callers
		}
	}

	got := map[string][]connectors.Caller{}
	for operation, callers := range connectors.AllowedCallers() {
		got[operation] = slices.Sorted(slices.Values(callers))
	}

	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("allowed callers = %v, want those of the contract %v", got, want)
	}
}

// goName is the name that oapi-codegen gives to an operationId.
func goName(operationID string) string {
	return string(unicode.ToUpper(rune(operationID[0]))) + operationID[1:]
}
