package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"area/server/internal/api"
	"area/server/internal/catalogue"
	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/connectorsclient"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/logging"
	"area/server/internal/secret"
	"area/server/internal/subscriptions/subscriptionstest"
	"area/server/internal/workflows"
	"area/server/internal/workflows/workflowstest"
)

// fakeAbout stands for the connectors: it gives about, or fails with err.
type fakeAbout struct {
	about connectorsapi.About
	err   error
}

func (f *fakeAbout) About(context.Context) (connectorsapi.About, error) {
	return f.about, f.err
}

// getAbout calls GET /api/about.json, without a session, on an API that
// reads the catalogue from c.
func getAbout(t *testing.T, c api.Catalogue) *httptest.ResponseRecorder {
	t.Helper()
	flows := workflows.NewService(workflowstest.NewStore(), &fakeCatalogue{}, slog.New(slog.DiscardHandler))
	server := newServerWithCatalogue(webOrigin, &fakeLinker{}, subscriptionstest.NewStore(), flows, c)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/about.json", nil)
	api.NewRouter(logging.New(io.Discard, slog.LevelInfo), server).ServeHTTP(recorder, request)
	return recorder
}

// catalogueOfTheConnectors is the catalogue of the registry of the
// connectors service.
func catalogueOfTheConnectors(t *testing.T) connectorsapi.About {
	t.Helper()
	registry, err := connectors.NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return catalogue.Build(registry)
}

// The API serves the catalogue that the connectors give, as they give it.
func TestGetAboutServesTheCatalogueOfTheConnectors(t *testing.T) {
	doc := catalogueOfTheConnectors(t)

	recorder := getAbout(t, &fakeAbout{about: doc})

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d %s, want 200", recorder.Code, recorder.Body)
	}
	var got, want any
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	encoded, _ := json.Marshal(doc)
	_ = json.Unmarshal(encoded, &want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("body =\n%s\nwant the catalogue of the connectors\n%s", recorder.Body, encoded)
	}
}

// From the registry of the connectors service to the client, through the
// internal API, the client of the connectors and the API, the catalogue
// follows the public contract: required fields, closed objects, ids, at
// least two languages.
func TestGetAboutFollowsThePublicContract(t *testing.T) {
	contract, err := openapi3.NewLoader().LoadFromFile("../../../contracts/openapi.yaml")
	if err != nil {
		t.Fatalf("load the contract: %v", err)
	}
	schema := contract.Components.Schemas["About"].Value

	recorder := getAbout(t, realConnectors(t))

	var body any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if err := schema.VisitJSON(body); err != nil {
		t.Fatalf("about.json does not follow the About schema of the contract: %v", err)
	}
}

// realConnectors serves the internal API of the connectors service, with its
// registry, and returns the client of the API to it.
func realConnectors(t *testing.T) *connectorsclient.Client {
	t.Helper()
	const token = "api-token-0000000000000000000000000000"
	registry, err := connectors.NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	discard := slog.New(slog.DiscardHandler)
	callers := connectors.NewCallers(config.CallerTokens{
		API:       secret.New(token),
		Scheduler: secret.New("scheduler-token-111111111111111111111"),
		Worker:    secret.New("worker-token-2222222222222222222222222"),
	})
	server := httptest.NewServer(connectors.NewRouter(callers,
		connectors.NewServer(registry, nil, nil, nil, http.DefaultClient, discard), discard))
	t.Cleanup(server.Close)
	client, err := connectorsclient.New(config.ConnectorsClient{URL: server.URL + connectors.BaseURL, Token: secret.New(token)})
	if err != nil {
		t.Fatalf("connectorsclient.New: %v", err)
	}
	return client
}

func TestGetAboutIsUnavailableWithoutTheConnectors(t *testing.T) {
	recorder := getAbout(t, &fakeAbout{err: connectorsclient.ErrUnreachable})

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
	if code, _ := apiError(t, recorder); code != "connectors_unavailable" {
		t.Fatalf("code = %q, want connectors_unavailable", code)
	}
}
