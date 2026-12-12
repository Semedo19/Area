package connectors

import (
	"context"

	"area/server/internal/generated/connectorsapi"
)

// GetAbout returns, for the API, the catalogue built from the registry
// (ADR 0012). It answers 500 internal_error until about.json is served (#41).
func (*Server) GetAbout(context.Context, connectorsapi.GetAboutRequestObject) (connectorsapi.GetAboutResponseObject, error) {
	return connectorsapi.GetAbout500JSONResponse{InternalErrorJSONResponse: connectorsapi.InternalErrorJSONResponse{
		Code:    connectorsapi.InternalErrorCodeInternalError,
		Message: "not implemented yet",
	}}, nil
}
