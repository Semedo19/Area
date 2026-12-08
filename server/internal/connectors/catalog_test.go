package connectors_test

import (
	"testing"

	"area/server/internal/connectors"
)

// TestNewRegistry fails the CI on a badly declared node type, before the
// connectors service refuses to start with it.
func TestNewRegistry(t *testing.T) {
	if _, err := connectors.NewRegistry(); err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
}
