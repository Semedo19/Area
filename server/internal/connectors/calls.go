package connectors

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"area/server/internal/node"
)

// errStore marks a failure of the SubscriptionStore: an error of the
// connectors themselves (500), never a failure of the node.
var errStore = errors.New("subscription store")

// nodeCall returns what a node of typeID receives when it runs for userID:
// the client and the account of the Subscription of userID to the service of
// the node, and that Subscription, to pause it if the service refuses its
// token. A node type id is "<service>.<name>" (node.NewRegistry checks it).
//
// The failures follow ADR 0013, without any call to the service:
//   - no Subscription: forbidden, permanent; once the service is linked, the
//     run can be replayed;
//   - a stored token that was altered: token_rejected, as for a token that
//     the service refuses, and the Subscription is paused (ADR 0027);
//   - a Subscription to reconnect: token_rejected, and the run waits for it.
//
// A service without credentials, linked without a Subscription, gets the
// bare client. An error of the store wraps errStore, a token sealed by a key
// that this service does not hold included: a 500, which pauses nothing.
// ExecuteReaction and PollAction give their node this same call; attrs name
// the call in the log of an altered token.
func (s *Server) nodeCall(ctx context.Context, userID uuid.UUID, typeID string, attrs []any) (node.Call, *Subscription, error) {
	service, _, _ := strings.Cut(typeID, ".")
	credential, ok := s.credentials[service]
	if !ok {
		return node.Call{HTTP: s.client}, nil, nil
	}
	sub, err := s.store.Find(ctx, userID, service)
	if errors.Is(err, ErrNotLinked) {
		return node.Call{}, nil, node.Permanent(node.CodeForbidden, service+" is not linked: link it, then replay the run")
	}
	if err != nil {
		return node.Call{}, nil, fmt.Errorf("%w: node %s: %w", errStore, typeID, err)
	}
	if sub.TokenAltered {
		// Neither the token nor its bytes in the log.
		s.logger.WarnContext(ctx, "stored token altered: the subscription waits for a new link",
			append(attrs, slog.String("service", service))...)
		return node.Call{}, &sub, node.Permanent(node.CodeTokenRejected,
			"the stored "+service+" token cannot be decrypted: link "+service+" again")
	}
	if sub.State != "active" {
		return node.Call{}, nil, node.Permanent(node.CodeTokenRejected, service+" must be linked again")
	}
	call, err := credential(s.client, sub)
	if err != nil {
		return node.Call{}, &sub, err
	}
	return call, &sub, nil
}
