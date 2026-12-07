package server

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"area/spikes/openapi/api"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

func check(t *testing.T, h http.Handler, method, path, body string, status int) error {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile("../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	router, err := gorillamux.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	route, params, err := router.FindRoute(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != status {
		t.Fatalf("%s %s : %d au lieu de %d", method, path, rec.Code, status)
	}
	return openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route},
		Status:                 rec.Code,
		Header:                 rec.Header(),
		Body:                   io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	})
}

func handler() http.Handler { return api.Handler(api.NewStrictHandler(Server{}, nil)) }

func TestResponsesMatchContract(t *testing.T) {
	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "/auth/login", `{"email":"demo@example.com","password":"x"}`, 200},
		{"POST", "/auth/login", `{"email":"autre@example.com","password":"x"}`, 401},
		{"GET", "/workflows", "", 200},
		{"GET", "/workflows/w1", "", 200},
		{"GET", "/workflows/inconnu", "", 404},
	} {
		if err := check(t, handler(), c.method, c.path, c.body, c.status); err != nil {
			t.Errorf("%s %s : %v", c.method, c.path, err)
		}
	}
}

func TestDivergenceIsDetected(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
	}{
		"champ manquant":     {200, `{"id":"w1","name":"demo","enabled":true}`},
		"mauvais type":       {200, `{"id":"w1","name":"demo","enabled":"oui","nodes":[]}`},
		"statut non déclaré": {418, `{}`},
	} {
		h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(c.status)
			io.WriteString(w, c.body)
		})
		if check(t, h, "GET", "/workflows/w1", "", c.status) == nil {
			t.Errorf("%s : divergence non détectée", name)
		}
	}
}

func TestExtraFieldIsDetected(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"w1","name":"demo","enabled":true,"nodes":[],"secret":"x"}`)
	})
	if check(t, h, "GET", "/workflows/w1", "", 200) == nil {
		t.Error("champ en trop non détecté")
	}
}
