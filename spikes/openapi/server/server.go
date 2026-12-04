package server

import (
	"context"

	"area/spikes/openapi/api"
)

type Server struct{}

var _ api.StrictServerInterface = Server{}

func (Server) Login(_ context.Context, r api.LoginRequestObject) (api.LoginResponseObject, error) {
	if r.Body.Email != "demo@example.com" {
		return api.Login401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse{Code: "unauthorized", Message: "identifiants refusés"}}, nil
	}
	return api.Login200JSONResponse{Token: "factice"}, nil
}

func (Server) ListWorkflows(_ context.Context, _ api.ListWorkflowsRequestObject) (api.ListWorkflowsResponseObject, error) {
	return api.ListWorkflows200JSONResponse{workflow()}, nil
}

func (Server) GetWorkflow(_ context.Context, r api.GetWorkflowRequestObject) (api.GetWorkflowResponseObject, error) {
	if r.Id != "w1" {
		return api.GetWorkflow404JSONResponse{Code: "not_found", Message: "workflow introuvable"}, nil
	}
	return api.GetWorkflow200JSONResponse(workflow()), nil
}

func workflow() api.Workflow {
	return api.Workflow{Id: "w1", Name: "demo", Enabled: true, Nodes: []api.Node{
		{Id: "n1", Kind: api.Trigger, Params: map[string]any{"repo": "area"}},
	}}
}
