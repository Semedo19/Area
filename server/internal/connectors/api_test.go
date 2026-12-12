package connectors_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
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
	logger := slog.New(slog.DiscardHandler)
	return connectors.NewRouter(callers, connectors.NewServer(testRegistry(), nil, nil, nil, http.DefaultClient, logger), logger)
}

// operation is a request to one operation of the internal contract, with a
// body that follows the contract.
type operation struct {
	name, method, path, body string
}

var health = operation{"GetHealth", http.MethodGet, "/internal/health", ""}

var about = operation{"GetAbout", http.MethodGet, "/internal/about.json", ""}

// linkOperations are the two steps of linking a service (ADR 0016).
var linkOperations = []operation{
	{"BuildAuthorizationURL", http.MethodPost, "/internal/subscriptions/github/authorization-url",
		`{"state":"s","code_challenge":"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM","redirect_uri":"http://localhost:8080/api/subscriptions/github/callback"}`},
	{"LinkSubscription", http.MethodPost, "/internal/subscriptions/github/link",
		`{"user_id":"00000000-0000-0000-0000-000000000001","code":"c","code_verifier":"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk","redirect_uri":"http://localhost:8080/api/subscriptions/github/callback"}`},
}

// call sends a request to the internal API with the Authorization header, if
// any.
func call(t *testing.T, method, path, authorization, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	testRouter().ServeHTTP(rec, req)
	return rec
}

// getHealth calls GET /internal/health with the Authorization header, if any.
func getHealth(t *testing.T, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	return call(t, http.MethodGet, "/internal/health", authorization, "")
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

// The token is checked before the body is read: an unknown caller learns
// nothing about what the operation expects.
func TestInternalAPIChecksTheTokenBeforeTheBody(t *testing.T) {
	rec := call(t, http.MethodPost, "/internal/subscriptions/github/link", "", "not json")

	wantError(t, rec, http.StatusUnauthorized, connectorsapi.InternalErrorCodeUnauthenticated)
}

func TestInternalAPIRefusesCallersNotAllowed(t *testing.T) {
	tokens := map[string]string{"scheduler": schedulerToken, "worker": workerToken}
	for _, op := range append([]operation{health, about, validateWorkflow}, linkOperations...) {
		for caller, token := range tokens {
			t.Run(caller+"/"+op.name, func(t *testing.T) {
				rec := call(t, op.method, op.path, "Bearer "+token, op.body)

				wantError(t, rec, http.StatusForbidden, connectorsapi.InternalErrorCodeCallerNotAllowed)
			})
		}
	}
}

// Past the checks of the caller, the API reaches the link operations. This
// router links no service, so they answer that github is unknown.
func TestInternalAPILetsTheAPIReachTheLinkOperations(t *testing.T) {
	for _, op := range linkOperations {
		t.Run(op.name, func(t *testing.T) {
			rec := call(t, op.method, op.path, "Bearer "+apiToken, op.body)

			wantError(t, rec, http.StatusNotFound, connectorsapi.InternalErrorCodeUnknownService)
		})
	}
}

func TestInternalAPIRefusesInvalidRequests(t *testing.T) {
	tests := []struct {
		name, body string
	}{
		{"a body that is not JSON", "not json"},
		{"a body larger than the limit", `{"state":"` + strings.Repeat("s", connectors.MaxBodyBytes) + `"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := call(t, http.MethodPost, "/internal/subscriptions/github/authorization-url", "Bearer "+apiToken, tt.body)

			wantError(t, rec, http.StatusBadRequest, connectorsapi.InternalErrorCodeInvalidRequest)
		})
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
	contract, err := openapi3.NewLoader().LoadFromFile(internalContract)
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

// The two contracts, from this package.
const (
	publicContract   = "../../../contracts/openapi.yaml"
	internalContract = "../../contracts/connectors.yaml"
)

// contractEnum returns the values of an enum schema of a contract.
func contractEnum(t *testing.T, file, schema string) []string {
	t.Helper()
	contract, err := openapi3.NewLoader().LoadFromFile(file)
	if err != nil {
		t.Fatalf("load %s: %v", file, err)
	}
	ref, ok := contract.Components.Schemas[schema]
	if !ok {
		t.Fatalf("%s has no schema %s", file, schema)
	}
	var out []string
	for _, v := range ref.Value.Enum {
		out = append(out, v.(string))
	}
	return out
}
