package connectors

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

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
	out, err := s.execute(ctx, uuid.UUID(call.UserId), call.NodeType, call.Params, attrs)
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
// When the service refuses the token, it is renewed once if it can be
// (callNode). When it still is, or the stored token was altered
// (ADR 0027), the Subscription is paused (needs_reconnect, ADR 0013), unless
// it already was: the worker holds the run, and the scheduler resumes it once
// the user links the service again. attrs name the run and the node in the
// logs.
func (s *Server) execute(ctx context.Context, userID uuid.UUID, typeID string, params map[string]any, attrs []any) (node.Values, error) {
	// An unknown type reads no Subscription: Execute answers
	// unknown_node_type.
	if _, known := s.registry.Lookup(node.KindReaction, typeID); !known {
		return s.registry.Execute(ctx, typeID, params, node.Call{HTTP: s.client})
	}
	var out node.Values
	err := s.callNode(ctx, userID, typeID, attrs, func(call node.Call) (err error) {
		out, err = s.registry.Execute(ctx, typeID, params, call)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// pauseOnRejectedToken returns err, the failure of a node of typeID that ran
// with sub, the Subscription of userID. When the token was rejected, by the
// service or because it was altered in the database, it first pauses sub
// (needs_reconnect, ADR 0013), unless it already was: an error of that pause
// wraps errStore. attrs name the call in the log of the pause.
func (s *Server) pauseOnRejectedToken(ctx context.Context, userID uuid.UUID, typeID string, sub *Subscription, err error, attrs []any) error {
	var failure *node.Error
	if sub == nil || !errors.As(err, &failure) || failure.Code != node.CodeTokenRejected {
		return err
	}
	service, _, _ := strings.Cut(typeID, ".")
	// The node may have used all of ctx before the refusal: the pause gets
	// its own short context.
	pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pauseTimeout)
	defer cancel()
	paused, pause := s.store.NeedsReconnect(pctx, userID, service, *sub)
	if pause != nil {
		return fmt.Errorf("%w: %w", errStore, pause)
	}
	if paused {
		s.logger.InfoContext(ctx, "subscription paused: its token was rejected",
			append(attrs, slog.String("service", service))...)
	}
	return err
}

// pauseTimeout bounds the pause of a Subscription after the node
// (config.ReactionTimeout): both fit in the write timeout of the server,
// which leaves 3 s after the node.
const pauseTimeout = 2 * time.Second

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
