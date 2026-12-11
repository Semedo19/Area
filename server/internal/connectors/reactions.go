package connectors

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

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
	out, err := s.registry.Execute(ctx, call.NodeType, call.Params, node.Call{HTTP: s.client})
	if err == nil {
		return connectorsapi.ExecuteReaction200JSONResponse{Outputs: out}, nil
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
