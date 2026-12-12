package connectors

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// SubscriptionStore records the subscriptions with their tokens.
type SubscriptionStore interface {
	// Link creates the subscription of userID to service, or updates it, with
	// tokens, and returns its state: active.
	Link(ctx context.Context, userID uuid.UUID, service string, tokens Tokens) (string, error)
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
