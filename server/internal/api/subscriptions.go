package api

import (
	"context"
	"errors"

	"area/server/internal/connectorsclient"
	"area/server/internal/generated/publicapi"
	"area/server/internal/subscriptions"
)

// The answers of the link flow that the contract names (ADR 0016).
var (
	invalidOAuthState = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeInvalidOauthState, Message: "unknown, expired or already used state",
	}
	noServiceToLink = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeNotFound, Message: "no such service to link on this server",
	}
	connectorsUnavailable = publicapi.ApiError{
		Code: publicapi.ApiErrorCodeConnectorsUnavailable, Message: "the services cannot be linked now, try again later",
	}
)

// ListSubscriptions lists the services that the user of the session has
// linked, without any token.
func (s *Server) ListSubscriptions(ctx context.Context, _ publicapi.ListSubscriptionsRequestObject) (publicapi.ListSubscriptionsResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.links.List(ctx, session.Account.ID)
	if err != nil {
		return nil, err
	}
	answer := make(publicapi.ListSubscriptions200JSONResponse, 0, len(list))
	for _, subscription := range list {
		answer = append(answer, publicapi.Subscription{
			Service: subscription.Service, State: publicapi.SubscriptionState(subscription.State),
		})
	}
	return answer, nil
}

// AuthorizeSubscription opens the link flow of a service, and returns the
// address of its consent page.
func (s *Server) AuthorizeSubscription(ctx context.Context, request publicapi.AuthorizeSubscriptionRequestObject) (publicapi.AuthorizeSubscriptionResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	client := subscriptions.Client(request.Body.Client)
	if client != subscriptions.ClientWeb && client != subscriptions.ClientMobile {
		return publicapi.AuthorizeSubscription400JSONResponse{BadRequestJSONResponse: badRequest("unknown client")}, nil
	}
	address, err := s.links.Authorize(ctx, session.Account.ID, request.Service, client)
	switch {
	case err == nil:
		return publicapi.AuthorizeSubscription200JSONResponse{AuthorizationUrl: address}, nil
	case errors.Is(err, subscriptions.ErrWebClientNotConfigured):
		return publicapi.AuthorizeSubscription400JSONResponse{
			BadRequestJSONResponse: badRequest("this server cannot send the browser back to the web client"),
		}, nil
	case errors.Is(err, connectorsclient.ErrUnknownService), errors.Is(err, connectorsclient.ErrServiceNotConfigured):
		return publicapi.AuthorizeSubscription404JSONResponse(noServiceToLink), nil
	case linkUnavailable(err):
		return publicapi.AuthorizeSubscription503JSONResponse{
			ConnectorsUnavailableJSONResponse: publicapi.ConnectorsUnavailableJSONResponse(connectorsUnavailable),
		}, nil
	default:
		return nil, err
	}
}

// SubscriptionCallback sends the browser back to the client that opened the
// link flow, with the outcome of the consent page in the fragment. It links
// nothing: the client ends the link with its own session (ADR 0016).
func (s *Server) SubscriptionCallback(ctx context.Context, request publicapi.SubscriptionCallbackRequestObject) (publicapi.SubscriptionCallbackResponseObject, error) {
	location, err := s.links.Callback(ctx, request.Service, request.Params.State,
		valueOf(request.Params.Code), valueOf(request.Params.Error))
	if errors.Is(err, subscriptions.ErrInvalidState) {
		return publicapi.SubscriptionCallback400JSONResponse(invalidOAuthState), nil
	}
	if err != nil {
		return nil, err
	}
	return publicapi.SubscriptionCallback302Response{
		Headers: publicapi.SubscriptionCallback302ResponseHeaders{Location: &location},
	}, nil
}

// CompleteSubscription ends the link flow under the session of the user:
// the state is used once, then the connectors exchange the code.
func (s *Server) CompleteSubscription(ctx context.Context, request publicapi.CompleteSubscriptionRequestObject) (publicapi.CompleteSubscriptionResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body.Code == "" {
		return publicapi.CompleteSubscription400JSONResponse(badRequest("missing code")), nil
	}
	state, err := s.links.Complete(ctx, session.Account.ID, request.Service, request.Body.State, request.Body.Code)
	switch {
	case err == nil:
		return publicapi.CompleteSubscription200JSONResponse{
			Service: request.Service, State: publicapi.SubscriptionState(state),
		}, nil
	case errors.Is(err, subscriptions.ErrInvalidState):
		return publicapi.CompleteSubscription400JSONResponse(invalidOAuthState), nil
	case errors.Is(err, connectorsclient.ErrCodeRejected):
		return publicapi.CompleteSubscription400JSONResponse{
			Code: publicapi.ApiErrorCodeOauthExchangeFailed, Message: "the service refused the authorization code",
		}, nil
	case errors.Is(err, connectorsclient.ErrUnknownService), errors.Is(err, connectorsclient.ErrServiceNotConfigured):
		return publicapi.CompleteSubscription404JSONResponse{NotFoundJSONResponse: publicapi.NotFoundJSONResponse(noServiceToLink)}, nil
	case linkUnavailable(err):
		return publicapi.CompleteSubscription503JSONResponse{
			ConnectorsUnavailableJSONResponse: publicapi.ConnectorsUnavailableJSONResponse(connectorsUnavailable),
		}, nil
	default:
		return nil, err
	}
}

// linkUnavailable reports whether err means that the link cannot be
// made now: the connectors are out of reach, they refuse the token of the API
// (a fault of the configuration, which they log, and the API at start-up), or
// the service did not answer them. The client learns to try again later.
func linkUnavailable(err error) bool {
	return errors.Is(err, connectorsclient.ErrUnreachable) || errors.Is(err, connectorsclient.ErrRefused) ||
		errors.Is(err, connectorsclient.ErrProviderUnavailable)
}

// badRequest is a 400 invalid_request answer.
func badRequest(message string) publicapi.BadRequestJSONResponse {
	return publicapi.BadRequestJSONResponse{Code: publicapi.ApiErrorCodeInvalidRequest, Message: message}
}

// valueOf returns the value of an optional parameter, or an empty string.
func valueOf(parameter *string) string {
	if parameter == nil {
		return ""
	}
	return *parameter
}
