package connectorsclient_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"area/server/internal/connectors"
	"area/server/internal/connectorsclient"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/httpserver"
)

// aWorkflow is a workflow of one REAction of testRegistry, whose trigger is
// not in the catalogue.
func aWorkflow(text string) connectorsapi.WorkflowValidationRequest {
	return connectorsapi.WorkflowValidationRequest{
		Trigger: connectorsapi.WorkflowTrigger{Type: "chat.mentioned", Params: connectorsapi.NodeParams{}},
		Reactions: []connectorsapi.WorkflowReaction{
			{Id: "node_1", Type: "chat.post", Params: connectorsapi.NodeParams{"outcome": text}},
		},
		AcceptedDeprecatedTypes: []string{},
	}
}

func TestClientValidatesAWorkflow(t *testing.T) {
	server := connectorsServer(t)

	answer, err := client(t, server.URL, apiToken).ValidateWorkflow(context.Background(), aWorkflow("ok"))

	if err != nil || len(answer.Problems) != 1 || answer.Problems[0].Path != "trigger.type" {
		t.Fatalf("ValidateWorkflow() = %+v, %v, want the unknown trigger", answer, err)
	}
	if len(answer.NodeSubscriptions) != 1 || answer.NodeSubscriptions[0] != (connectorsapi.NodeSubscription{Node: "node_1", Service: "chat"}) {
		t.Fatalf("node_subscriptions = %v, want node_1 on chat", answer.NodeSubscriptions)
	}
}

// A workflow that would go over the limit of the connectors is not sent: the
// error comes from what the caller sends.
func TestClientDoesNotSendAWorkflowOverTheLimit(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	t.Cleanup(server.Close)

	_, err := client(t, server.URL, apiToken).ValidateWorkflow(context.Background(),
		aWorkflow(strings.Repeat("x", connectorsclient.MaxBodyBytes)))

	if !errors.Is(err, connectorsclient.ErrTooLarge) || calls.Load() != 0 {
		t.Fatalf("ValidateWorkflow() = %v after %d calls, want ErrTooLarge and no call", err, calls.Load())
	}
}

// Connectors that do not answer make the check fail as unreachable, so that
// the API answers 503.
func TestClientGivesUpOnConnectorsThatDoNotAnswer(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := client(t, server.URL, apiToken).ValidateWorkflow(ctx, aWorkflow("ok"))

	if !errors.Is(err, connectorsclient.ErrUnreachable) {
		t.Fatalf("ValidateWorkflow() = %v, want ErrUnreachable", err)
	}
}

func TestClientReportsARefusedValidation(t *testing.T) {
	server := connectorsServer(t)

	_, err := client(t, server.URL, workerToken).ValidateWorkflow(context.Background(), aWorkflow("ok"))

	if !errors.Is(err, connectorsclient.ErrRefused) {
		t.Fatalf("ValidateWorkflow() = %v, want ErrRefused", err)
	}
}

// The API must get its 503 before its own server cuts the connection.
func TestValidateTimeoutLetsTheAPIAnswer(t *testing.T) {
	if connectorsclient.ValidateTimeout >= httpserver.WriteTimeout/2 {
		t.Fatalf("ValidateTimeout = %v, want well under the write timeout of the API, %v",
			connectorsclient.ValidateTimeout, httpserver.WriteTimeout)
	}
}

// The client and the connectors share the limit of the internal contract.
func TestMaxBodyBytesIsTheLimitOfTheConnectors(t *testing.T) {
	if connectorsclient.MaxBodyBytes != connectors.MaxBodyBytes {
		t.Fatalf("MaxBodyBytes = %d, want the one of the connectors, %d", connectorsclient.MaxBodyBytes, connectors.MaxBodyBytes)
	}
}
