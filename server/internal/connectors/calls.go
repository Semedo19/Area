package connectors

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"area/server/internal/node"
	"area/server/internal/secret"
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
// An access token that expires within renewMargin is renewed first, when the
// Subscription holds a refresh token (ADR 0008).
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
	if s.renewable(service, &sub) && !sub.ExpiresAt.IsZero() && sub.ExpiresAt.Before(s.now().Add(renewMargin)) {
		if sub, err = s.renew(ctx, userID, service, sub, attrs); err != nil {
			return node.Call{}, &sub, err
		}
	}
	call, err := credential(s.client, sub)
	if err != nil {
		return node.Call{}, &sub, err
	}
	return call, &sub, nil
}

// renewMargin: an access token that expires within it is renewed before the
// call (ADR 0008), so that it does not expire during the call.
const renewMargin = time.Minute

// callNode runs do, a node of typeID, for userID, with the call of nodeCall.
// When the service refuses the token, a Subscription that holds a refresh
// token is renewed, unless another call renewed it in the meantime, and do
// runs once more, once (ADR 0008): a 401 means that the service did nothing.
// A token still refused then pauses the Subscription (pauseOnRejectedToken).
// Its error is the failure of the node, or wraps errStore.
func (s *Server) callNode(ctx context.Context, userID uuid.UUID, typeID string, attrs []any, do func(node.Call) error) error {
	service, _, _ := strings.Cut(typeID, ".")
	call, sub, err := s.nodeCall(ctx, userID, typeID, attrs)
	if err == nil {
		err = do(call)
		if rejectedToken(err) && s.renewable(service, sub) {
			var fresh Subscription
			fresh, err = s.renew(ctx, userID, service, *sub, attrs)
			sub = &fresh
			if err == nil {
				if call, err = s.credentials[service](s.client, fresh); err == nil {
					err = do(call)
				}
			}
		}
	}
	return s.pauseOnRejectedToken(ctx, userID, typeID, sub, err, attrs)
}

// rejectedToken reports a node that failed because the service refused its
// token.
func rejectedToken(err error) bool {
	var failure *node.Error
	return errors.As(err, &failure) && failure.Code == node.CodeTokenRejected
}

// renewable reports whether sub, a Subscription to service, can get a new
// access token: it holds a refresh token, and the client of this server at
// the service is set. Otherwise, a token that the service refuses pauses the
// Subscription at once (ADR 0013).
func (s *Server) renewable(service string, sub *Subscription) bool {
	provider, ok := s.providers[service]
	return sub != nil && sub.Refreshable && ok && provider.configured()
}

// renew gives seen, the Subscription of userID to service, a new access
// token (SubscriptionStore.Renew), and returns the Subscription to call the
// service with. Its error is the failure of the node, which comes with the
// Subscription to pause for it, or wraps errStore.
func (s *Server) renew(ctx context.Context, userID uuid.UUID, service string, seen Subscription, attrs []any) (Subscription, error) {
	attrs = append(attrs, slog.String("service", service))
	provider := s.providers[service]
	fresh, renewed, err := s.store.Renew(ctx, userID, service, seen, func(ctx context.Context, refresh secret.Value) (Tokens, error) {
		tokens, err := provider.refresh(ctx, s.client, refresh, s.now())
		if err != nil {
			return Tokens{}, s.refreshFailure(ctx, service, err, attrs)
		}
		return tokens, nil
	})
	var failure *node.Error
	switch {
	case errors.As(err, &failure):
		return seen, err
	case err != nil:
		return seen, fmt.Errorf("%w: renew the %s token: %w", errStore, service, err)
	case fresh.TokenAltered:
		s.logger.WarnContext(ctx, "stored token altered: the subscription waits for a new link", attrs...)
		return fresh, node.Permanent(node.CodeTokenRejected,
			"the stored "+service+" token cannot be decrypted: link "+service+" again")
	case fresh.State != "active":
		return fresh, node.Permanent(node.CodeTokenRejected, service+" must be linked again")
	}
	if renewed {
		s.logger.InfoContext(ctx, "access token renewed",
			append(attrs, slog.Time("expires_at", fresh.ExpiresAt))...)
	}
	return fresh, nil
}

// refreshFailure classifies err, a refresh that failed (ADR 0008, ADR 0013):
// a refresh token refused, invalid_grant or invalid_scope, is token_rejected,
// which pauses the Subscription; a client or a request of this server that the
// service refuses fails for good, until the server is set right, without a
// pause; a limit of the service or a service that does not answer is worth
// another try. The log never quotes a token: err does not hold one.
func (s *Server) refreshFailure(ctx context.Context, service string, err error, attrs []any) error {
	switch {
	case errors.Is(err, errRateLimited):
		s.logger.WarnContext(ctx, "refresh: the service limits the calls", append(attrs, slog.Any("error", err))...)
		return node.Temporary(node.CodeRateLimited, "the service limits the renewal of the token")
	case errors.Is(err, errCodeRejected):
		return node.Permanent(node.CodeTokenRejected, "the service refuses the refresh token: link "+service+" again")
	case errors.Is(err, errClientRejected), errors.Is(err, errRequestRejected):
		s.logger.ErrorContext(ctx, "refresh: the service refuses the client or the request of this server",
			append(attrs, slog.Any("error", err))...)
		return node.Permanent(node.CodeForbidden, "the service refuses the client or the request of this server")
	case errors.Is(err, context.DeadlineExceeded):
		return node.Temporary(node.CodeTimeout, "the service did not renew the token in time")
	default:
		s.logger.WarnContext(ctx, "refresh: the service did not answer", append(attrs, slog.Any("error", err))...)
		return node.Temporary(node.CodeServiceUnavailable, "the service did not renew the token")
	}
}
