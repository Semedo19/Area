package connectors

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"area/server/internal/secret"
)

// SubscriptionStore records the subscriptions with their tokens.
type SubscriptionStore interface {
	// Link creates the subscription of userID to service, or updates it, with
	// tokens, and returns its state: active.
	Link(ctx context.Context, userID uuid.UUID, service string, tokens Tokens) (string, error)
	// Find returns the subscription of userID to service, or ErrNotLinked
	// when the user never linked it.
	Find(ctx context.Context, userID uuid.UUID, service string) (Subscription, error)
	// NeedsReconnect pauses the subscription that Find returned as seen,
	// once the service refused its token: its state becomes needs_reconnect
	// (ADR 0008, ADR 0013). A subscription linked again since is left as is.
	NeedsReconnect(ctx context.Context, userID uuid.UUID, service string, seen Subscription) error
}

// ErrNotLinked is the answer of Find for a service that the user never
// linked.
var ErrNotLinked = errors.New("the service is not linked")

// Subscription is what the nodes of a service need of the Subscription of a
// user: never given to a node as is, but turned into its node.Call.
type Subscription struct {
	// State is active or needs_reconnect (ADR 0008).
	State string
	// Access is the delegated token of the user, empty for a service linked
	// without one, such as Discord.
	Access secret.Value
	// Account is the Discord server where the bot was added (ADR 0019),
	// empty for the other services.
	Account string
}

// Querier runs SQL: a *pgxpool.Pool in the service, a *pgx.Conn in tests.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PostgresStore keeps the subscriptions in the table subscription, as the
// role area_connectors, the only one that reads and writes the tokens
// (00010, 00014).
type PostgresStore struct {
	db Querier
}

var _ SubscriptionStore = (*PostgresStore)(nil)

// NewPostgresStore returns a SubscriptionStore that runs its queries on db.
func NewPostgresStore(db Querier) *PostgresStore {
	return &PostgresStore{db: db}
}

// Link writes the subscription in one statement. A subscription that was to
// reconnect becomes active, and reconnected_at notes the end of its pause,
// which the scheduler reads (ADR 0010). The tokens are stored in clear until
// #75 encrypts them. An empty token or account is stored NULL: linking again
// replaces them all, the Discord server included (ADR 0019).
func (s *PostgresStore) Link(ctx context.Context, userID uuid.UUID, service string, tokens Tokens) (string, error) {
	var expiresAt *time.Time
	if !tokens.ExpiresAt.IsZero() {
		expiresAt = &tokens.ExpiresAt
	}
	var access, refresh []byte
	if tokens.Access != "" {
		access = []byte(tokens.Access)
	}
	if tokens.Refresh != "" {
		refresh = []byte(tokens.Refresh)
	}
	var account *string
	if tokens.Account != "" {
		account = &tokens.Account
	}
	var state string
	err := s.db.QueryRow(ctx, `
		INSERT INTO subscription (user_id, service, state, access_token, refresh_token, access_token_expires_at, account)
		VALUES ($1, $2, 'active', $3, $4, $5, $6)
		ON CONFLICT (user_id, service) DO UPDATE SET
			state = 'active',
			reconnected_at = CASE WHEN subscription.state = 'needs_reconnect' THEN now()
				ELSE subscription.reconnected_at END,
			access_token = EXCLUDED.access_token,
			refresh_token = EXCLUDED.refresh_token,
			access_token_expires_at = EXCLUDED.access_token_expires_at,
			account = EXCLUDED.account
		RETURNING state`,
		userID, service, access, refresh, expiresAt, account).Scan(&state)
	if err != nil {
		return "", fmt.Errorf("record the subscription: %w", err)
	}
	return state, nil
}

// Find reads the subscription of one user to one service: the key
// (user_id, service) is unique, so a node never gets the token of another
// user nor of another service.
func (s *PostgresStore) Find(ctx context.Context, userID uuid.UUID, service string) (Subscription, error) {
	var state string
	var access []byte
	var account *string
	err := s.db.QueryRow(ctx, `
		SELECT state, access_token, account FROM subscription
		WHERE user_id = $1 AND service = $2`,
		userID, service).Scan(&state, &access, &account)
	if errors.Is(err, pgx.ErrNoRows) {
		return Subscription{}, ErrNotLinked
	}
	if err != nil {
		return Subscription{}, fmt.Errorf("read the subscription: %w", err)
	}
	sub := Subscription{State: state, Access: secret.New(string(access))}
	if account != nil {
		sub.Account = *account
	}
	return sub, nil
}

// NeedsReconnect writes needs_reconnect only while the subscription still
// holds the token and the account that were refused: if the user linked the
// service again during the call, the new link stays active. The empty values
// of Find stand for NULL, as in Link.
func (s *PostgresStore) NeedsReconnect(ctx context.Context, userID uuid.UUID, service string, seen Subscription) error {
	var access []byte
	if token := seen.Access.Reveal(); token != "" {
		access = []byte(token)
	}
	var account *string
	if seen.Account != "" {
		account = &seen.Account
	}
	_, err := s.db.Exec(ctx, `
		UPDATE subscription SET state = 'needs_reconnect'
		WHERE user_id = $1 AND service = $2 AND state = 'active'
			AND access_token IS NOT DISTINCT FROM $3 AND account IS NOT DISTINCT FROM $4`,
		userID, service, access, account)
	if err != nil {
		return fmt.Errorf("pause the subscription: %w", err)
	}
	return nil
}
