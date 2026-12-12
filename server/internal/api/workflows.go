package api

import (
	"context"
	"errors"
	"fmt"

	"area/server/internal/generated/publicapi"
	"area/server/internal/workflows"
)

// The answers of the workflow operations that the contract names (ADR 0007,
// ADR 0023).
var (
	workflowNotFound = publicapi.ApiError{Code: publicapi.ApiErrorCodeNotFound, Message: "no such workflow"}
	workflowActive   = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeWorkflowActive, Message: "deactivate the workflow first",
	}
	workflowRunning = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeWorkflowHasRunningRuns, Message: "a run of the workflow is not over yet",
	}
	workflowModified = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeWorkflowModified, Message: "the workflow changed since it was read: read it again",
	}
	workflowTooLarge = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeInvalidRequest, Message: "workflow too large to check",
	}
	workflowNULText = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeInvalidRequest, Message: "a text of the workflow holds the NUL character",
	}
	catalogueUnavailable = publicapi.ConnectorsUnavailableJSONResponse{
		Code: publicapi.ApiErrorCodeConnectorsUnavailable, Message: "workflows cannot be checked now, try again later",
	}
)

// ListWorkflows lists the workflows of the user of the session, the latest
// created first.
func (s *Server) ListWorkflows(ctx context.Context, _ publicapi.ListWorkflowsRequestObject) (publicapi.ListWorkflowsResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.workflows.List(ctx, session.Account.ID)
	if err != nil {
		return nil, err
	}
	answer := make(publicapi.ListWorkflows200JSONResponse, 0, len(list))
	for _, w := range list {
		answer = append(answer, workflowOf(w))
	}
	return answer, nil
}

// CreateWorkflow checks a workflow and records it, inactive.
func (s *Server) CreateWorkflow(ctx context.Context, request publicapi.CreateWorkflowRequestObject) (publicapi.CreateWorkflowResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := request.Body
	created, err := s.workflows.Create(ctx, session.Account.ID, definitionOf(in.Name, in.Trigger, in.Reactions, in.Condition))
	var invalid *workflows.ValidationError
	switch {
	case err == nil:
		return publicapi.CreateWorkflow201JSONResponse(workflowOf(created)), nil
	case errors.As(err, &invalid):
		body, err := validationErrors(invalid)
		return publicapi.CreateWorkflow422JSONResponse{ValidationFailedJSONResponse: body}, err
	case errors.Is(err, workflows.ErrTooLarge):
		return publicapi.CreateWorkflow400JSONResponse{BadRequestJSONResponse: publicapi.BadRequestJSONResponse(workflowTooLarge)}, nil
	case errors.Is(err, workflows.ErrNULText):
		return publicapi.CreateWorkflow400JSONResponse{BadRequestJSONResponse: publicapi.BadRequestJSONResponse(workflowNULText)}, nil
	case errors.Is(err, workflows.ErrCatalogueUnavailable):
		return publicapi.CreateWorkflow503JSONResponse{ConnectorsUnavailableJSONResponse: catalogueUnavailable}, nil
	default:
		return nil, err
	}
}

// GetWorkflow returns a workflow of the user of the session.
func (s *Server) GetWorkflow(ctx context.Context, request publicapi.GetWorkflowRequestObject) (publicapi.GetWorkflowResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	w, err := s.workflows.Get(ctx, session.Account.ID, request.WorkflowId)
	switch {
	case err == nil:
		return publicapi.GetWorkflow200JSONResponse(workflowOf(w)), nil
	case errors.Is(err, workflows.ErrNotFound):
		return publicapi.GetWorkflow404JSONResponse{NotFoundJSONResponse: publicapi.NotFoundJSONResponse(workflowNotFound)}, nil
	default:
		return nil, err
	}
}

// UpdateWorkflow replaces the definition of an inactive workflow without a
// running run, read by the client at the version it sends.
func (s *Server) UpdateWorkflow(ctx context.Context, request publicapi.UpdateWorkflowRequestObject) (publicapi.UpdateWorkflowResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	in := request.Body
	updated, err := s.workflows.Update(ctx, session.Account.ID, request.WorkflowId, in.Version,
		definitionOf(in.Name, in.Trigger, in.Reactions, in.Condition))
	var invalid *workflows.ValidationError
	switch {
	case err == nil:
		return publicapi.UpdateWorkflow200JSONResponse(workflowOf(updated)), nil
	case errors.As(err, &invalid):
		body, err := validationErrors(invalid)
		return publicapi.UpdateWorkflow422JSONResponse{ValidationFailedJSONResponse: body}, err
	case errors.Is(err, workflows.ErrNotFound):
		return publicapi.UpdateWorkflow404JSONResponse{NotFoundJSONResponse: publicapi.NotFoundJSONResponse(workflowNotFound)}, nil
	case conflict(err) != nil:
		return publicapi.UpdateWorkflow409JSONResponse{ConflictJSONResponse: publicapi.ConflictJSONResponse(*conflict(err))}, nil
	case errors.Is(err, workflows.ErrTooLarge):
		return publicapi.UpdateWorkflow400JSONResponse{BadRequestJSONResponse: publicapi.BadRequestJSONResponse(workflowTooLarge)}, nil
	case errors.Is(err, workflows.ErrNULText):
		return publicapi.UpdateWorkflow400JSONResponse{BadRequestJSONResponse: publicapi.BadRequestJSONResponse(workflowNULText)}, nil
	case errors.Is(err, workflows.ErrCatalogueUnavailable):
		return publicapi.UpdateWorkflow503JSONResponse{ConnectorsUnavailableJSONResponse: catalogueUnavailable}, nil
	default:
		return nil, err
	}
}

// DeleteWorkflow deletes an inactive workflow without a running run, with
// its history of runs.
func (s *Server) DeleteWorkflow(ctx context.Context, request publicapi.DeleteWorkflowRequestObject) (publicapi.DeleteWorkflowResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	err = s.workflows.Delete(ctx, session.Account.ID, request.WorkflowId)
	switch {
	case err == nil:
		return publicapi.DeleteWorkflow204Response{}, nil
	case errors.Is(err, workflows.ErrNotFound):
		return publicapi.DeleteWorkflow404JSONResponse{NotFoundJSONResponse: publicapi.NotFoundJSONResponse(workflowNotFound)}, nil
	case conflict(err) != nil:
		return publicapi.DeleteWorkflow409JSONResponse{ConflictJSONResponse: publicapi.ConflictJSONResponse(*conflict(err))}, nil
	default:
		return nil, err
	}
}

// ActivateWorkflow checks a workflow and the services it uses, then activates
// it. A workflow already active is returned as it is.
func (s *Server) ActivateWorkflow(ctx context.Context, request publicapi.ActivateWorkflowRequestObject) (publicapi.ActivateWorkflowResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	activated, err := s.workflows.Activate(ctx, session.Account.ID, request.WorkflowId)
	var invalid *workflows.ValidationError
	switch {
	case err == nil:
		return publicapi.ActivateWorkflow200JSONResponse(workflowOf(activated)), nil
	case errors.As(err, &invalid):
		body, err := validationErrors(invalid)
		return publicapi.ActivateWorkflow422JSONResponse{ValidationFailedJSONResponse: body}, err
	case errors.Is(err, workflows.ErrNotFound):
		return publicapi.ActivateWorkflow404JSONResponse{NotFoundJSONResponse: publicapi.NotFoundJSONResponse(workflowNotFound)}, nil
	case errors.Is(err, workflows.ErrCatalogueUnavailable):
		return publicapi.ActivateWorkflow503JSONResponse{ConnectorsUnavailableJSONResponse: catalogueUnavailable}, nil
	default:
		return nil, err
	}
}

// DeactivateWorkflow stops the new runs of a workflow.
func (s *Server) DeactivateWorkflow(ctx context.Context, request publicapi.DeactivateWorkflowRequestObject) (publicapi.DeactivateWorkflowResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	w, err := s.workflows.Deactivate(ctx, session.Account.ID, request.WorkflowId)
	switch {
	case err == nil:
		return publicapi.DeactivateWorkflow200JSONResponse(workflowOf(w)), nil
	case errors.Is(err, workflows.ErrNotFound):
		return publicapi.DeactivateWorkflow404JSONResponse{NotFoundJSONResponse: publicapi.NotFoundJSONResponse(workflowNotFound)}, nil
	default:
		return nil, err
	}
}

// SetWorkflowPausePolicy sets what becomes of the items that come during a
// pause, at any time.
func (s *Server) SetWorkflowPausePolicy(ctx context.Context, request publicapi.SetWorkflowPausePolicyRequestObject) (publicapi.SetWorkflowPausePolicyResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	// The generated code does not check an enum.
	if !request.Body.PausePolicy.Valid() {
		return publicapi.SetWorkflowPausePolicy400JSONResponse{BadRequestJSONResponse: badRequest("unknown pause policy")}, nil
	}
	w, err := s.workflows.SetPausePolicy(ctx, session.Account.ID, request.WorkflowId, workflows.PausePolicy(request.Body.PausePolicy))
	switch {
	case err == nil:
		return publicapi.SetWorkflowPausePolicy200JSONResponse(workflowOf(w)), nil
	case errors.Is(err, workflows.ErrNotFound):
		return publicapi.SetWorkflowPausePolicy404JSONResponse{NotFoundJSONResponse: publicapi.NotFoundJSONResponse(workflowNotFound)}, nil
	default:
		return nil, err
	}
}

// conflict returns the 409 answer of err, or nil if err is no conflict.
func conflict(err error) *publicapi.ApiError {
	switch {
	case errors.Is(err, workflows.ErrActive):
		return &workflowActive
	case errors.Is(err, workflows.ErrRunning):
		return &workflowRunning
	case errors.Is(err, workflows.ErrModified):
		return &workflowModified
	default:
		return nil
	}
}

// validationErrors turns the problems of a workflow into the 422 answer of
// the contract. A code outside ValidationErrorCode is a bug, never sent.
func validationErrors(invalid *workflows.ValidationError) (publicapi.ValidationFailedJSONResponse, error) {
	errs := make([]publicapi.ValidationError, 0, len(invalid.Problems))
	for _, problem := range invalid.Problems {
		code := publicapi.ValidationErrorCode(problem.Code)
		if !code.Valid() {
			return publicapi.ValidationFailedJSONResponse{}, fmt.Errorf("workflow problem %q is outside ValidationErrorCode", problem.Code)
		}
		answer := publicapi.ValidationError{Code: code, Path: problem.Path}
		if len(problem.Args) > 0 {
			args := problem.Args
			answer.Args = &args
		}
		errs = append(errs, answer)
	}
	return publicapi.ValidationFailedJSONResponse{Errors: errs}, nil
}
