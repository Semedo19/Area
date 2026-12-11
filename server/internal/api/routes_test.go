package api_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"area/server/internal/api"
	"area/server/internal/logging"
)

func serve(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	router := api.NewRouter(logging.New(io.Discard, slog.LevelInfo), newServer())
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	router.ServeHTTP(recorder, request)
	return recorder
}

// apiError decodes an ApiError answer, the error format of the contract.
func apiError(t *testing.T, recorder *httptest.ResponseRecorder) (code, message string) {
	t.Helper()
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q, want JSON", got)
	}
	var body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not an ApiError: %q: %v", recorder.Body.String(), err)
	}
	return body.Code, body.Message
}

func TestOperationsAreMountedUnderAPI(t *testing.T) {
	// No feature implements GET /about.json yet: it answers 500
	// internal_error, which the contract declares on every endpoint.
	recorder := serve(t, http.MethodGet, "/api/about.json", "")

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	if code, _ := apiError(t, recorder); code != "internal_error" {
		t.Fatalf("code = %q, want internal_error", code)
	}
}

func TestUnknownRouteUnderAPIIsANotFoundAPIError(t *testing.T) {
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, "/api/no-such-route"},
		{http.MethodDelete, "/api/about.json"}, // known path, method not in the contract
	} {
		recorder := serve(t, request.method, request.path, "")

		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s %s: status = %d, want 404", request.method, request.path, recorder.Code)
		}
		if code, _ := apiError(t, recorder); code != "not_found" {
			t.Fatalf("%s %s: code = %q, want not_found", request.method, request.path, code)
		}
	}
}

func TestOperationsAreNotServedWithoutThePrefix(t *testing.T) {
	recorder := serve(t, http.MethodGet, "/about.json", "")

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 outside /api", recorder.Code)
	}
}

func TestUnreadablePathParameterIsAnInvalidRequest(t *testing.T) {
	recorder := serve(t, http.MethodGet, "/api/workflows/not-a-uuid", "")

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	code, message := apiError(t, recorder)
	if code != "invalid_request" || message != "invalid parameter workflow_id" {
		t.Fatalf("ApiError = %q, %q, want invalid_request naming workflow_id", code, message)
	}
	if strings.Contains(recorder.Body.String(), "not-a-uuid") {
		t.Fatalf("the answer quotes the value sent: %q", recorder.Body.String())
	}
}

func TestUnreadableQueryParameterIsAnInvalidRequest(t *testing.T) {
	recorder := serve(t, http.MethodGet, "/api/runs?limit=many", "")

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if code, message := apiError(t, recorder); code != "invalid_request" || message != "invalid parameter limit" {
		t.Fatalf("ApiError = %q, %q, want invalid_request naming limit", code, message)
	}
}

func TestUnreadableBodyIsAnInvalidRequest(t *testing.T) {
	recorder := serve(t, http.MethodPost, "/api/auth/token", `{"email": `)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if code, message := apiError(t, recorder); code != "invalid_request" || message != "invalid request body" {
		t.Fatalf("ApiError = %q, %q, want invalid_request on the body", code, message)
	}
}

func TestBodyLargerThanTheLimitIsAnInvalidRequest(t *testing.T) {
	body := `{"email": "` + strings.Repeat("a", api.MaxBodyBytes) + `", "password": "x"}`

	recorder := serve(t, http.MethodPost, "/api/auth/token", body)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if code, _ := apiError(t, recorder); code != "invalid_request" {
		t.Fatalf("code = %q, want invalid_request", code)
	}
}

func TestRequestLogKeepsTheRoute(t *testing.T) {
	var logs strings.Builder
	router := api.NewRouter(logging.New(&logs, slog.LevelInfo), newServer())

	router.ServeHTTP(httptest.NewRecorder(),
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/workflows/not-a-uuid", nil))

	if !strings.Contains(logs.String(), `"route":"GET /api/workflows/{workflow_id}"`) {
		t.Fatalf("request log without the route pattern: %q", logs.String())
	}
}

func TestDescriptionIsTheContract(t *testing.T) {
	contract, err := os.ReadFile("../../../contracts/openapi.yaml")
	if err != nil {
		t.Fatalf("read the contract: %v", err)
	}

	recorder := serve(t, http.MethodGet, "/api/openapi.yaml", "")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/yaml") {
		t.Fatalf("Content-Type = %q, want application/yaml", got)
	}
	if recorder.Body.String() != string(contract) {
		t.Fatal("served description differs from contracts/openapi.yaml: run go generate ./...")
	}
}

func TestInterfaceIsServedWithoutThirdParty(t *testing.T) {
	if recorder := serve(t, http.MethodGet, "/api/docs", ""); recorder.Code != http.StatusMovedPermanently ||
		recorder.Header().Get("Location") != "/api/docs/" {
		t.Fatalf("/api/docs: status %d, Location %q, want a redirect to /api/docs/",
			recorder.Code, recorder.Header().Get("Location"))
	}

	page := serve(t, http.MethodGet, "/api/docs/", "")

	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "swagger-ui-bundle.js") {
		t.Fatalf("/api/docs/: status %d, want the Swagger UI page", page.Code)
	}
	csp := page.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || !strings.Contains(csp, "default-src 'none'") {
		t.Fatalf("Content-Security-Policy = %q, want scripts from this server only", csp)
	}
	for _, file := range []string{"swagger-ui-bundle.js", "swagger-ui.css", "init.js", "swagger-ui-LICENSE"} {
		if recorder := serve(t, http.MethodGet, "/api/docs/"+file, ""); recorder.Code != http.StatusOK {
			t.Errorf("/api/docs/%s: status %d, want 200", file, recorder.Code)
		}
	}
}
