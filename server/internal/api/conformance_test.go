package api_test

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// The conformance test of #83 (ADR 0006): every answer that a test of this
// package receives from the router is checked against contracts/openapi.yaml,
// by conform. Its status must be declared for its operation, and its headers
// and body must follow the contract. When the whole package ran, TestMain
// then checks that each operation of the contract had at least one success
// and one failure answer checked.

const contractPath = "../../../contracts/openapi.yaml"

// loadedContract is the contract and its router, loaded once for the whole
// package by contract.
type loadedContract struct {
	doc    *openapi3.T
	router routers.Router
}

var contract = sync.OnceValues(func() (loadedContract, error) {
	doc, err := openapi3.NewLoader().LoadFromFile(contractPath)
	if err != nil {
		return loadedContract{}, fmt.Errorf("load the contract: %w", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		return loadedContract{}, fmt.Errorf("the contract is not valid: %w", err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		return loadedContract{}, fmt.Errorf("route the contract: %w", err)
	}
	return loadedContract{doc: doc, router: router}, nil
})

// checked records, for each operation, the kinds of answers checked against
// the contract: "success" for a 2xx or 3xx, "failure" for a 4xx or 5xx.
var checked = struct {
	sync.Mutex
	answers map[string]map[string]bool
}{answers: map[string]map[string]bool{}}

// conform fails the test unless the answer in recorder to request follows the
// contract, then records it for the coverage of TestMain.
func conform(t *testing.T, request *http.Request, body []byte, recorder *httptest.ResponseRecorder) {
	t.Helper()
	operation, err := divergence(request, body, recorder)
	if err != nil {
		t.Fatalf("%s %s: the %d answer does not follow the contract:\n%v\nbody: %s",
			request.Method, request.URL.Path, recorder.Code, err, recorder.Body)
	}
	if operation != "" {
		record(operation, recorder.Code)
	}
}

// divergence returns the operation of request, and why the answer in recorder
// does not follow the contract, if it does not. A request outside the
// contract (a path or method it does not declare, the documentation pages)
// has no operation, and nothing to check: the router answers it with its own
// 404 or 405, which routes_test.go covers.
func divergence(request *http.Request, body []byte, recorder *httptest.ResponseRecorder) (string, error) {
	loaded, err := contract()
	if err != nil {
		return "", err
	}
	route, params, err := loaded.router.FindRoute(request)
	if err != nil {
		return "", nil
	}
	// The request is rebuilt: the router has read its body.
	request = request.Clone(request.Context())
	request.Body = io.NopCloser(bytes.NewReader(body))
	input := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request:    request,
			PathParams: params,
			Route:      route,
		},
		Status: recorder.Code,
		Header: recorder.Header(),
		Body:   io.NopCloser(bytes.NewReader(recorder.Body.Bytes())),
		Options: &openapi3filter.Options{
			// A status the operation does not declare is a divergence,
			// not a fallback to its default answer.
			IncludeResponseStatus: true,
			MultiError:            true,
		},
	}
	id := route.Operation.OperationID
	if err := openapi3filter.ValidateResponse(request.Context(), input); err != nil {
		return id, fmt.Errorf("%s: %w", id, err)
	}
	return id, nil
}

func record(operation string, status int) {
	kind := "success"
	if status >= http.StatusBadRequest {
		kind = "failure"
	}
	checked.Lock()
	defer checked.Unlock()
	if checked.answers[operation] == nil {
		checked.answers[operation] = map[string]bool{}
	}
	checked.answers[operation][kind] = true
}

// serveChecked sends request to router and checks the answer against the
// contract: every helper of this package that calls the router goes through
// it.
func serveChecked(t *testing.T, router http.Handler, request *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	var body []byte
	if request.Body != nil {
		var err error
		if body, err = io.ReadAll(request.Body); err != nil {
			t.Fatalf("read the request body: %v", err)
		}
	}
	request.Body = io.NopCloser(bytes.NewReader(body))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	request.Body = io.NopCloser(bytes.NewReader(body))
	conform(t, request, body, recorder)
	return recorder
}

// notImplementedYet lists the operations that answer 500 "not implemented
// yet" to everyone (server.go), with the issue that implements each one. Two
// checks read it: TestMain, which waives their success answer, and
// TestEveryOperationWithASessionIsChecked (isolation_test.go), which waives
// their isolation. Once an operation answers a success, its line must go:
// both checks fail until it does.
//
// An operation added to the contract before its code (§ "Changer un
// contrat") goes here too, with a failure answer checked: the coverage of
// TestMain fails otherwise.
var notImplementedYet = map[string]string{
	"replayRun":              "#281, the replay of ADR 0013",
	"deleteSubscription":     "#282",
	"adminListUsers":         "#131, ADR 0035",
	"adminUpdateUser":        "#131, ADR 0035",
	"adminListUserWorkflows": "#132, ADR 0035",
	"adminListServices":      "#131, ADR 0035",
	"adminUpdateService":     "#131, ADR 0035",
	"adminListAudit":         "#132, ADR 0035",
}

// missingAnswers lists the operations of the contract with no success or no
// failure answer checked, and the entries of notImplementedYet that name no
// operation, sorted.
func missingAnswers() ([]string, error) {
	loaded, err := contract()
	if err != nil {
		return nil, err
	}
	var missing []string
	known := map[string]bool{}
	for _, path := range loaded.doc.Paths.InMatchingOrder() {
		for method, operation := range loaded.doc.Paths.Value(path).Operations() {
			known[operation.OperationID] = true
			missing = append(missing, missingFor(method, path, operation.OperationID)...)
		}
	}
	for id := range notImplementedYet {
		if !known[id] {
			missing = append(missing, fmt.Sprintf("%s: in notImplementedYet, but no operation of the contract", id))
		}
	}
	slices.Sort(missing)
	return missing, nil
}

func missingFor(method, path, id string) []string {
	var missing []string
	answers := checked.answers[id]
	issue, waived := notImplementedYet[id]
	switch {
	case waived && answers["success"]:
		missing = append(missing, fmt.Sprintf("%s %s (%s): it answers a success now, remove it from notImplementedYet (%s)",
			method, path, id, issue))
	case !waived && !answers["success"]:
		missing = append(missing, fmt.Sprintf("%s %s (%s): no success answer checked", method, path, id))
	}
	if !answers["failure"] {
		missing = append(missing, fmt.Sprintf("%s %s (%s): no failure answer checked", method, path, id))
	}
	return missing
}

// TestMain runs the tests, then, when the whole package ran, fails if an
// operation of the contract lacks a success or a failure answer checked: a
// divergence on an operation that no test calls would go unseen (ADR 0006).
func TestMain(m *testing.M) {
	flag.Parse()
	code := m.Run()
	if code != 0 || filtered() {
		os.Exit(code)
	}
	missing, err := missingAnswers()
	if err != nil {
		fmt.Fprintln(os.Stderr, "conformance:", err)
		os.Exit(1)
	}
	if len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "conformance: each operation needs a success and a failure answer checked (ADR 0006):\n  %s\n",
			strings.Join(missing, "\n  "))
		os.Exit(1)
	}
	os.Exit(code)
}

// filtered tells whether only part of the tests ran, or none (-run, -skip,
// -short, -list):
// the coverage of the contract is then not complete, and not checked.
func filtered() bool {
	for _, name := range []string{"test.run", "test.skip", "test.list"} {
		if f := flag.Lookup(name); f != nil && f.Value.String() != "" {
			return true
		}
	}
	return testing.Short()
}
