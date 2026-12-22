package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The answers that no other test of this package checked against the
// contract, so that each operation has a success and a failure answer (ADR
// 0006, conformance_test.go).

// The lists of a user need a session: without one, the answer is the 401 of
// the contract.
func TestListsWithoutASessionAreUnauthenticated(t *testing.T) {
	for _, path := range []string{"/api/workflows", "/api/subscriptions"} {
		t.Run(path, func(t *testing.T) {
			c := newClient(t)

			recorder := c.do(http.MethodGet, path, "")

			if code, _ := apiError(t, recorder); recorder.Code != http.StatusUnauthorized || code != "unauthenticated" {
				t.Fatalf("%s without a session = %d %s, want 401 unauthenticated", path, recorder.Code, code)
			}
		})
	}
}

// The public operations that no feature implements yet (notImplementedYet)
// answer the 500 ApiError of the contract. Those that need a session are
// called by TestEveryOperationWithASessionIsChecked (isolation_test.go), with
// no database, and checked there.
func TestPublicOperationsNotImplementedAnswerTheirError(t *testing.T) {
	for _, op := range []struct{ name, method, path, body string }{
		{"confirmAccount", http.MethodPost, "/api/auth/confirm", `{"token":"a-token-from-a-link"}`},
		{"resendConfirmation", http.MethodPost, "/api/auth/confirm/resend", `{"email":"someone@example.com"}`},
		{"authorizeOidc", http.MethodPost, "/api/auth/oidc/authorize", `{"client":"mobile"}`},
		{"oidcCallback", http.MethodGet, "/api/auth/oidc/callback?state=a-state&code=a-code", ""},
		{"completeOidcSession", http.MethodPost, "/api/auth/oidc/session", `{"state":"a-state","code":"a-code"}`},
		{"completeOidcToken", http.MethodPost, "/api/auth/oidc/token",
			`{"state":"a-state","code":"a-code","binding":"a-binding"}`},
	} {
		t.Run(op.name, func(t *testing.T) {
			c := newClient(t)

			recorder := c.do(op.method, op.path, op.body)

			if code, _ := apiError(t, recorder); recorder.Code != http.StatusInternalServerError || code != "internal_error" {
				t.Fatalf("%s = %d %s, want 500 internal_error", op.name, recorder.Code, code)
			}
		})
	}
}

// The checker itself: an answer that differs from the contract fails it, so
// that changing an answer without changing the contract breaks a test (#83).
func TestDivergenceFindsAnAnswerThatLeavesTheContract(t *testing.T) {
	const healthy = `{"dependencies":[{"name":"database","state":"ok","required":true,"duration_ms":3}]}`
	for _, tc := range []struct {
		name, contentType, body string
		status                  int
		diverges                bool
	}{
		{"the answer of the contract", "application/json", healthy, http.StatusOK, false},
		{"a field the contract does not declare", "application/json",
			`{"dependencies":[],"uptime":12}`, http.StatusOK, true},
		{"a required field missing", "application/json",
			`{"dependencies":[{"name":"database","state":"ok","required":true}]}`, http.StatusOK, true},
		{"a value outside its enum", "application/json",
			`{"dependencies":[{"name":"database","state":"fine","required":true,"duration_ms":3}]}`, http.StatusOK, true},
		{"a list sent as null", "application/json", `{"dependencies":null}`, http.StatusOK, true},
		{"a status the operation does not declare", "application/json", healthy, http.StatusTeapot, true},
		{"a content type the contract does not declare", "text/plain", healthy, http.StatusOK, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil)
			recorder := httptest.NewRecorder()
			recorder.Header().Set("Content-Type", tc.contentType)
			recorder.WriteHeader(tc.status)
			_, _ = recorder.WriteString(tc.body) // a recorder never fails to write

			operation, err := divergence(request, nil, recorder)

			if operation != "getHealth" {
				t.Fatalf("operation = %q, want getHealth", operation)
			}
			if (err != nil) != tc.diverges {
				t.Fatalf("divergence = %v, want a divergence: %t", err, tc.diverges)
			}
		})
	}
}

// A request outside the contract has no operation to check.
func TestDivergenceIgnoresARequestOutsideTheContract(t *testing.T) {
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/docs/", nil)

	operation, err := divergence(request, nil, httptest.NewRecorder())

	if operation != "" || err != nil {
		t.Fatalf("divergence = %q, %v, want no operation and no error", operation, err)
	}
}
