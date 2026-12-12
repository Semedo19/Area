package connectorsclient_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"area/server/internal/catalogue"
	"area/server/internal/connectorsclient"
	"area/server/internal/httpserver"
)

func TestClientReadsTheCatalogue(t *testing.T) {
	server := connectorsServer(t)

	doc, err := client(t, server.URL, apiToken).About(context.Background())

	if err != nil {
		t.Fatalf("About: %v", err)
	}
	if want := catalogue.Build(testRegistry()); !reflect.DeepEqual(doc, want) {
		t.Fatalf("About() =\n%+v\nwant the catalogue of the registry\n%+v", doc, want)
	}
}

func TestClientReportsARefusedCatalogue(t *testing.T) {
	server := connectorsServer(t)

	_, err := client(t, server.URL, workerToken).About(context.Background())

	if !errors.Is(err, connectorsclient.ErrRefused) {
		t.Fatalf("About() = %v, want ErrRefused", err)
	}
}

func TestClientReportsAFailedCatalogue(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal_error","message":"internal error"}`))
	}))
	t.Cleanup(server.Close)

	_, err := client(t, server.URL, apiToken).About(context.Background())

	if err == nil || errors.Is(err, connectorsclient.ErrUnreachable) {
		t.Fatalf("About() = %v, want the answer of the connectors", err)
	}
}

func TestClientGivesUpOnACatalogueThatDoesNotCome(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := client(t, server.URL, apiToken).About(ctx)

	if !errors.Is(err, connectorsclient.ErrUnreachable) {
		t.Fatalf("About() = %v, want ErrUnreachable", err)
	}
}

// The API must get its 503 before its own server cuts the connection.
func TestAboutTimeoutLetsTheAPIAnswer(t *testing.T) {
	if connectorsclient.AboutTimeout >= httpserver.WriteTimeout/2 {
		t.Fatalf("AboutTimeout = %v, want well under the write timeout of the API, %v",
			connectorsclient.AboutTimeout, httpserver.WriteTimeout)
	}
}
