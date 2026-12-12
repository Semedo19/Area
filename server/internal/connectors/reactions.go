package connectors

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"area/server/internal/config"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/node"
	"area/server/internal/outbound"
)

// ExecuteReaction executes a REAction for the worker (ADR 0013). A failure of
// the node is an answer, 422 with its classified code; only an error of the
// connectors themselves is a 500.
func (s *Server) ExecuteReaction(ctx context.Context, request connectorsapi.ExecuteReactionRequestObject) (connectorsapi.ExecuteReactionResponseObject, error) {
	call := request.Body
	// The REAction is cut before the server would drop its answer
	// (config.ReactionTimeout): the worker always gets one, timeout included.
	ctx, cancel := context.WithTimeout(ctx, config.ReactionTimeout)
	defer cancel()
	attrs := []any{
		slog.String("run_id", call.RunId.String()), slog.String("node_id", call.NodeId),
		slog.String("node_type", call.NodeType),
	}
	out, err := s.execute(ctx, uuid.UUID(call.UserId), call.NodeType, call.Params)
	if err == nil {
		return connectorsapi.ExecuteReaction200JSONResponse{Outputs: out}, nil
	}
	if errors.Is(err, errStore) {
		return nil, err
	}

	failure := classifyNodeError(err)
	code := connectorsapi.ReactionErrorCode(failure.Code)
	if !code.Valid() {
		// A connector chose a code outside the closed list (ADR 0013): a bug,
		// which the worker must not record as is.
		return nil, fmt.Errorf("reaction %s failed with %q, outside ReactionErrorCode", call.NodeType, failure.Code)
	}
	s.logger.InfoContext(ctx, "reaction failed", append(attrs,
		slog.String("error_code", failure.Code), slog.Bool("retryable", failure.Retryable))...)
	return connectorsapi.ExecuteReaction422JSONResponse{
		Code: code, Message: failure.Message, Retryable: failure.Retryable,
	}, nil
}

// execute runs a REAction for userID, with the client and the account of
// the Subscription of userID to its service (nodeCall). Its error is the
// failure of the node, or wraps errStore.
//
// When the service refuses the token, the Subscription is paused
// (needs_reconnect, ADR 0013), unless it already was: the worker holds the
// run, and the scheduler resumes it once the user links the service again.
func (s *Server) execute(ctx context.Context, userID uuid.UUID, typeID string, params map[string]any) (node.Values, error) {
	// An unknown type reads no Subscription: Execute answers
	// unknown_node_type.
	if _, known := s.registry.Lookup(node.KindReaction, typeID); !known {
		return s.registry.Execute(ctx, typeID, params, node.Call{HTTP: s.client})
	}
	call, sub, err := s.nodeCall(ctx, userID, typeID)
	if err == nil {
		var out node.Values
		if out, err = s.registry.Execute(ctx, typeID, params, call); err == nil {
			return out, nil
		}
	}

	var failure *node.Error
	if sub != nil && errors.As(err, &failure) && failure.Code == node.CodeTokenRejected {
		service, _, _ := strings.Cut(typeID, ".")
		if pause := s.store.NeedsReconnect(ctx, userID, service, *sub); pause != nil {
			return nil, fmt.Errorf("%w: %w", errStore, pause)
		}
		s.logger.InfoContext(ctx, "subscription paused: the service refused its token", slog.String("service", service))
	}
	return nil, err
}

// classifyNodeError returns the classified failure of a node. A node type
// should classify its own errors; one that did not is classified from the
// error alone (network, timeout), never with its text, which may quote a URL
// holding a secret.
func classifyNodeError(err error) *node.Error {
	var failure *node.Error
	if errors.As(err, &failure) {
		return failure
	}
	return outbound.Classify(nil, err)
}
