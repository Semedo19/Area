// Package connectors holds the connectors service: the node types of every
// third-party service, and the registry built from them at start-up
// (ADR 0005).
package connectors

import (
	"area/server/internal/connectors/github"
	"area/server/internal/node"
)

// NewRegistry lists every service and its node types. Adding a node type
// adds it to its service; adding a service adds one line here (ENG-EXT).
func NewRegistry() (*node.Registry, error) {
	return node.NewRegistry(
		github.NewService(github.APIURL),
	)
}
