package connectors

import (
	"context"

	"area/server/internal/generated/connectorsapi"
)

// PollAction polls an Action for the scheduler (ADR 0010). It answers 500
// internal_error until the connectors implement it (#230).
func (*Server) PollAction(context.Context, connectorsapi.PollActionRequestObject) (connectorsapi.PollActionResponseObject, error) {
	return connectorsapi.PollAction500JSONResponse{InternalErrorJSONResponse: connectorsapi.InternalErrorJSONResponse{
		Code:    connectorsapi.InternalErrorCodeInternalError,
		Message: "not implemented yet",
	}}, nil
}
