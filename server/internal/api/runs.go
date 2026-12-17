package api

import (
	"context"
	"errors"

	"area/server/internal/generated/publicapi"
	"area/server/internal/runs"
)

// The bounds of the limit of GET /runs, as the contract declares them.
const (
	defaultRunLimit = 50
	maxRunLimit     = 100
)

var runNotFound = publicapi.ApiError{Code: publicapi.ApiErrorCodeNotFound, Message: "no such run"}

// ListRuns returns a page of the runs of the user of the session, the latest
// first (#73). A workflow of another user, like an unknown one, gives an
// empty page: the contract declares no 404 here.
func (s *Server) ListRuns(ctx context.Context, request publicapi.ListRunsRequestObject) (publicapi.ListRunsResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	params := request.Params
	// The generated code reads the parameters but checks neither the bounds
	// nor the enumerations of the contract.
	limit := defaultRunLimit
	if params.Limit != nil {
		if *params.Limit < 1 || *params.Limit > maxRunLimit {
			return publicapi.ListRuns400JSONResponse{BadRequestJSONResponse: badRequest("invalid parameter limit")}, nil
		}
		limit = *params.Limit
	}
	filter := runs.Filter{WorkflowID: params.WorkflowId}
	if params.Status != nil {
		if !params.Status.Valid() {
			return publicapi.ListRuns400JSONResponse{BadRequestJSONResponse: badRequest("invalid parameter status")}, nil
		}
		status := string(*params.Status)
		filter.Status = &status
	}
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}

	page, err := s.runs.List(ctx, session.Account.ID, filter, cursor, limit)
	switch {
	case errors.Is(err, runs.ErrInvalidCursor):
		return publicapi.ListRuns400JSONResponse{BadRequestJSONResponse: badRequest("invalid parameter cursor")}, nil
	case err != nil:
		return nil, err
	}
	answer := publicapi.ListRuns200JSONResponse{Items: make([]publicapi.RunSummary, 0, len(page.Items))}
	for _, r := range page.Items {
		answer.Items = append(answer.Items, runSummaryOf(r))
	}
	if page.NextCursor != "" {
		answer.NextCursor = &page.NextCursor
	}
	return answer, nil
}

// GetRun returns a run of the user of the session, with its steps (#73).
func (s *Server) GetRun(ctx context.Context, request publicapi.GetRunRequestObject) (publicapi.GetRunResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	run, err := s.runs.Get(ctx, session.Account.ID, request.RunId)
	switch {
	case err == nil:
		return publicapi.GetRun200JSONResponse(runOf(run)), nil
	case errors.Is(err, runs.ErrNotFound):
		return publicapi.GetRun404JSONResponse{NotFoundJSONResponse: publicapi.NotFoundJSONResponse(runNotFound)}, nil
	default:
		return nil, err
	}
}

func runSummaryOf(r runs.Summary) publicapi.RunSummary {
	return publicapi.RunSummary{
		Id:           r.ID,
		WorkflowId:   r.WorkflowID,
		WorkflowName: r.WorkflowName,
		Status:       publicapi.RunStatus(r.Status),
		CreatedAt:    r.CreatedAt,
		FinishedAt:   r.FinishedAt,
	}
}

func runOf(r runs.Run) publicapi.Run {
	steps := make([]publicapi.RunStep, 0, len(r.Steps))
	for _, step := range r.Steps {
		steps = append(steps, runStepOf(step))
	}
	outputs := publicapi.PublishedValues(r.TriggerOutputs)
	if outputs == nil {
		outputs = publicapi.PublishedValues{}
	}
	return publicapi.Run{
		Id:             r.ID,
		WorkflowId:     r.WorkflowID,
		WorkflowName:   r.WorkflowName,
		Status:         publicapi.RunStatus(r.Status),
		CreatedAt:      r.CreatedAt,
		FinishedAt:     r.FinishedAt,
		TriggerType:    r.TriggerType,
		TriggerOutputs: outputs,
		Steps:          steps,
	}
}

// runStepOf leaves out what the contract leaves out: the outputs of a step
// that published none, and missing_values when no value was missing.
func runStepOf(s runs.Step) publicapi.RunStep {
	step := publicapi.RunStep{
		NodeId:      s.NodeID,
		Kind:        publicapi.RunStepKind(s.Kind),
		NodeType:    s.NodeType,
		Status:      publicapi.StepStatus(s.Status),
		Attempts:    s.Attempts,
		StartedAt:   s.StartedAt,
		FinishedAt:  s.FinishedAt,
		LeftMissing: s.LeftMissing,
	}
	if s.Outputs != nil {
		outputs := publicapi.PublishedValues(s.Outputs)
		step.Outputs = &outputs
	}
	if len(s.MissingValues) > 0 {
		step.MissingValues = &s.MissingValues
	}
	if s.Branch != nil {
		branch := publicapi.RunStepBranch(*s.Branch)
		step.Branch = &branch
	}
	if s.Error != nil {
		step.Error = &publicapi.StepError{Code: publicapi.StepErrorCode(s.Error.Code), Message: s.Error.Message}
	}
	return step
}
