package connectors

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"area/server/internal/config"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/node"
)

// PollAction polls an Action for the scheduler (ADR 0010). A failure of the
// node is an answer, 422 with its classified code, as for ExecuteReaction;
// only an error of the connectors themselves is a 500.
func (s *Server) PollAction(ctx context.Context, request connectorsapi.PollActionRequestObject) (connectorsapi.PollActionResponseObject, error) {
	call := request.Body
	// A poll gets the same bound as a REAction (config.ReactionTimeout): the
	// scheduler always gets an answer before the server would drop it.
	ctx, cancel := context.WithTimeout(ctx, config.ReactionTimeout)
	defer cancel()
	attrs := []any{slog.String("watch_id", call.WatchId.String()), slog.String("node_type", call.NodeType)}
	result, err := s.poll(ctx, uuid.UUID(call.UserId), call.NodeType, call.Params, call.Since, attrs)
	if err == nil {
		return connectorsapi.PollAction200JSONResponse(pollResult(result)), nil
	}
	if errors.Is(err, errStore) {
		return nil, err
	}

	failure := classifyNodeError(err)
	code := connectorsapi.ReactionErrorCode(failure.Code)
	if !code.Valid() {
		// A connector chose a code outside the closed list (ADR 0013): a bug.
		return nil, fmt.Errorf("action %s failed with %q, outside ReactionErrorCode", call.NodeType, failure.Code)
	}
	s.logger.InfoContext(ctx, "action poll failed", append(attrs,
		slog.String("error_code", failure.Code), slog.Bool("retryable", failure.Retryable))...)
	return connectorsapi.PollAction422JSONResponse{
		Code: code, Message: failure.Message, Retryable: failure.Retryable,
	}, nil
}

// poll runs an Action for userID, with the client and the account of the
// Subscription of userID to its service (nodeCall), and pauses that
// Subscription when the service refuses its token, as execute does. Its
// error is the failure of the node, or wraps errStore.
func (s *Server) poll(ctx context.Context, userID uuid.UUID, typeID string, params map[string]any, since time.Time, attrs []any) (node.PollResult, error) {
	// An unknown type reads no Subscription: Poll answers unknown_node_type.
	if _, known := s.registry.Lookup(node.KindAction, typeID); !known {
		return s.registry.Poll(ctx, typeID, params, since, node.Call{HTTP: s.client})
	}
	call, sub, err := s.nodeCall(ctx, userID, typeID, attrs)
	if err == nil {
		var result node.PollResult
		if result, err = s.registry.Poll(ctx, typeID, params, since, call); err == nil {
			return result, nil
		}
	}
	return node.PollResult{}, s.pauseOnRejectedToken(ctx, userID, typeID, sub, err, attrs)
}

// pollResult turns what Registry.Poll found into the answer of the contract.
func pollResult(r node.PollResult) connectorsapi.PollResult {
	out := connectorsapi.PollResult{
		Occurrences: make([]connectorsapi.Occurrence, len(r.Occurrences)),
		Rejected:    make([]connectorsapi.RejectedItem, len(r.Rejected)),
	}
	for i, occ := range r.Occurrences {
		out.Occurrences[i] = connectorsapi.Occurrence{Id: occ.ID, At: occ.At, Outputs: occ.Outputs}
	}
	for i, rej := range r.Rejected {
		out.Rejected[i] = connectorsapi.RejectedItem{Index: rej.Index, Id: rej.ID, Reason: rej.Reason}
	}
	return out
}
