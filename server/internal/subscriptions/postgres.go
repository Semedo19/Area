package subscriptions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier runs SQL: a *pgxpool.Pool in the service, a *pgx.Conn in tests.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PostgresStore keeps the states in oauth_state, and reads the subscriptions
// in subscription, as the role area_api: it can read neither the tokens nor
// the states of another service (00010, 00014).
type PostgresStore struct {
	db Querier
}

var _ Store = (*PostgresStore)(nil)

// NewPostgresStore returns a Store that runs its queries on db.
func NewPostgresStore(db Querier) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) SaveState(ctx context.Context, hash StateHash, state State) error {
	// The expired states of the user go first: a user who gives up a flow
	// leaves no state behind for long.
	if _, err := s.db.Exec(ctx, `DELETE FROM oauth_state WHERE user_id = $1 AND expires_at <= now()`, state.UserID); err != nil {
		return fmt.Errorf("delete the expired states: %w", err)
	}
	_, err := s.db.Exec(ctx,
		`INSERT INTO oauth_state (state_hash, user_id, service, client, code_verifier, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		hash[:], state.UserID, state.Service, string(state.Client), state.Verifier, state.ExpiresAt)
	if err != nil {
		return fmt.Errorf("insert the state: %w", err)
	}
	return nil
}

func (s *PostgresStore) StateClient(ctx context.Context, hash StateHash, service string, now time.Time) (Client, error) {
	var client string
	err := s.db.QueryRow(ctx,
		`SELECT client FROM oauth_state WHERE state_hash = $1 AND service = $2 AND expires_at > $3`,
		hash[:], service, now).Scan(&client)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvalidState
	}
	if err != nil {
		return "", fmt.Errorf("read the state: %w", err)
	}
	return Client(client), nil
}

func (s *PostgresStore) ConsumeState(ctx context.Context, hash StateHash, userID uuid.UUID, service string, now time.Time) (string, error) {
	// One statement: two completions of the same state cannot both get its
	// verifier.
	var verifier string
	err := s.db.QueryRow(ctx,
		`DELETE FROM oauth_state
		WHERE state_hash = $1 AND user_id = $2 AND service = $3 AND expires_at > $4
		RETURNING code_verifier`,
		hash[:], userID, service, now).Scan(&verifier)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvalidState
	}
	if err != nil {
		return "", fmt.Errorf("use the state: %w", err)
	}
	return verifier, nil
}

func (s *PostgresStore) List(ctx context.Context, userID uuid.UUID) ([]Subscription, error) {
	rows, err := s.db.Query(ctx,
		`SELECT service, state FROM subscription WHERE user_id = $1 ORDER BY service`, userID)
	if err != nil {
		return nil, fmt.Errorf("list the subscriptions: %w", err)
	}
	subscriptions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Subscription, error) {
		var subscription Subscription
		err := row.Scan(&subscription.Service, &subscription.State)
		return subscription, err
	})
	if err != nil {
		return nil, fmt.Errorf("list the subscriptions: %w", err)
	}
	return subscriptions, nil
}
