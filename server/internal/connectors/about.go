package connectors

import (
	"context"

	"area/server/internal/catalogue"
	"area/server/internal/generated/connectorsapi"
)

// GetAbout returns, for the API, the catalogue built from the registry
// (ADR 0012). The registry never changes once the service has started: every
// call returns the same document.
func (s *Server) GetAbout(context.Context, connectorsapi.GetAboutRequestObject) (connectorsapi.GetAboutResponseObject, error) {
	return connectorsapi.GetAbout200JSONResponse(catalogue.Build(s.registry)), nil
}
