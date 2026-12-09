package api

import (
	"context"

	"area/server/internal/generated/publicapi"
)

// Server implements every operation of the public contract
// (publicapi.StrictServerInterface, ADR 0015). Each feature replaces the
// method of its operations; until then, an operation answers 500
// internal_error, a response that the contract declares on every endpoint.
// The routes are therefore all mounted, and the compiler lists what a
// contract change adds. The features add their dependencies (database,
// connectors) as fields.
type Server struct{}

var _ publicapi.StrictServerInterface = (*Server)(nil)

// notImplemented is the answer of an operation that no feature implements yet.
var notImplemented = publicapi.InternalErrorJSONResponse{
	Code:    publicapi.ApiErrorCodeInternalError,
	Message: "not implemented yet",
}

func (*Server) GetAbout(context.Context, publicapi.GetAboutRequestObject) (publicapi.GetAboutResponseObject, error) {
	return publicapi.GetAbout500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) ConfirmAccount(context.Context, publicapi.ConfirmAccountRequestObject) (publicapi.ConfirmAccountResponseObject, error) {
	return publicapi.ConfirmAccount500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) ResendConfirmation(context.Context, publicapi.ResendConfirmationRequestObject) (publicapi.ResendConfirmationResponseObject, error) {
	return publicapi.ResendConfirmation500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) Register(context.Context, publicapi.RegisterRequestObject) (publicapi.RegisterResponseObject, error) {
	return publicapi.Register500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) DeleteSession(context.Context, publicapi.DeleteSessionRequestObject) (publicapi.DeleteSessionResponseObject, error) {
	return publicapi.DeleteSession500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) CreateSession(context.Context, publicapi.CreateSessionRequestObject) (publicapi.CreateSessionResponseObject, error) {
	return publicapi.CreateSession500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) CreateToken(context.Context, publicapi.CreateTokenRequestObject) (publicapi.CreateTokenResponseObject, error) {
	return publicapi.CreateToken500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) GetMe(context.Context, publicapi.GetMeRequestObject) (publicapi.GetMeResponseObject, error) {
	return publicapi.GetMe500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) ListRuns(context.Context, publicapi.ListRunsRequestObject) (publicapi.ListRunsResponseObject, error) {
	return publicapi.ListRuns500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) GetRun(context.Context, publicapi.GetRunRequestObject) (publicapi.GetRunResponseObject, error) {
	return publicapi.GetRun500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) ReplayRun(context.Context, publicapi.ReplayRunRequestObject) (publicapi.ReplayRunResponseObject, error) {
	return publicapi.ReplayRun500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) ListSubscriptions(context.Context, publicapi.ListSubscriptionsRequestObject) (publicapi.ListSubscriptionsResponseObject, error) {
	return publicapi.ListSubscriptions500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) DeleteSubscription(context.Context, publicapi.DeleteSubscriptionRequestObject) (publicapi.DeleteSubscriptionResponseObject, error) {
	return publicapi.DeleteSubscription500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) AuthorizeSubscription(context.Context, publicapi.AuthorizeSubscriptionRequestObject) (publicapi.AuthorizeSubscriptionResponseObject, error) {
	return publicapi.AuthorizeSubscription500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) SubscriptionCallback(context.Context, publicapi.SubscriptionCallbackRequestObject) (publicapi.SubscriptionCallbackResponseObject, error) {
	return publicapi.SubscriptionCallback500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) CompleteSubscription(context.Context, publicapi.CompleteSubscriptionRequestObject) (publicapi.CompleteSubscriptionResponseObject, error) {
	return publicapi.CompleteSubscription500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) ListWorkflows(context.Context, publicapi.ListWorkflowsRequestObject) (publicapi.ListWorkflowsResponseObject, error) {
	return publicapi.ListWorkflows500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) CreateWorkflow(context.Context, publicapi.CreateWorkflowRequestObject) (publicapi.CreateWorkflowResponseObject, error) {
	return publicapi.CreateWorkflow500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) DeleteWorkflow(context.Context, publicapi.DeleteWorkflowRequestObject) (publicapi.DeleteWorkflowResponseObject, error) {
	return publicapi.DeleteWorkflow500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) GetWorkflow(context.Context, publicapi.GetWorkflowRequestObject) (publicapi.GetWorkflowResponseObject, error) {
	return publicapi.GetWorkflow500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) UpdateWorkflow(context.Context, publicapi.UpdateWorkflowRequestObject) (publicapi.UpdateWorkflowResponseObject, error) {
	return publicapi.UpdateWorkflow500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) ActivateWorkflow(context.Context, publicapi.ActivateWorkflowRequestObject) (publicapi.ActivateWorkflowResponseObject, error) {
	return publicapi.ActivateWorkflow500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) DeactivateWorkflow(context.Context, publicapi.DeactivateWorkflowRequestObject) (publicapi.DeactivateWorkflowResponseObject, error) {
	return publicapi.DeactivateWorkflow500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}

func (*Server) SetWorkflowPausePolicy(context.Context, publicapi.SetWorkflowPausePolicyRequestObject) (publicapi.SetWorkflowPausePolicyResponseObject, error) {
	return publicapi.SetWorkflowPausePolicy500JSONResponse{InternalErrorJSONResponse: notImplemented}, nil
}
