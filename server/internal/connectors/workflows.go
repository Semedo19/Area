package connectors

import (
	"context"

	"area/server/internal/generated/connectorsapi"
)

// ValidateWorkflow checks, for the API, the rules of a workflow that depend
// on the catalogue (ADR 0023). It answers 500 internal_error until the
// workflow API implements it (#42).
func (*Server) ValidateWorkflow(context.Context, connectorsapi.ValidateWorkflowRequestObject) (connectorsapi.ValidateWorkflowResponseObject, error) {
	return connectorsapi.ValidateWorkflow500JSONResponse{InternalErrorJSONResponse: connectorsapi.InternalErrorJSONResponse{
		Code:    connectorsapi.InternalErrorCodeInternalError,
		Message: "not implemented yet",
	}}, nil
}
