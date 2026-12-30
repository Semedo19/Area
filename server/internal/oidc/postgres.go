package oidc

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
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PostgresStore keeps the logins in progress in oidc_login, and the links in
// oidc_link, as the role area_api.
type PostgresStore struct {
	db Querier
}

var _ Store = (*PostgresStore)(nil)

// NewPostgresStore returns a Store that runs its queries on db.
func NewPostgresStore(db Querier) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) SaveLogin(ctx context.Context, state Hash, login Login) error {
	// No user to scope the clean-up to: every expired login goes, by the
	// index on expires_at.
	if _, err := s.db.Exec(ctx, `DELETE FROM oidc_login WHERE expires_at <= now()`); err != nil {
		return fmt.Errorf("delete the expired logins: %w", err)
	}
	_, err := s.db.Exec(ctx,
		`INSERT INTO oidc_login (state_hash, binding_hash, client, nonce, code_verifier, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		state[:], login.Binding[:], string(login.Client), login.Nonce, login.Verifier, login.ExpiresAt)
	if err != nil {
		return fmt.Errorf("insert the login: %w", err)
	}
	return nil
}

func (s *PostgresStore) Flow(ctx context.Context, state Hash, now time.Time) (Flow, error) {
	// A state is 32 random bytes: it is never in both tables.
	var client string
	var link bool
	err := s.db.QueryRow(ctx,
		`SELECT client, false FROM oidc_login WHERE state_hash = $1 AND expires_at > $2
		UNION ALL
		SELECT client, true FROM oidc_link WHERE state_hash = $1 AND expires_at > $2`,
		state[:], now).Scan(&client, &link)
	if errors.Is(err, pgx.ErrNoRows) {
		return Flow{}, ErrInvalidState
	}
	if err != nil {
		return Flow{}, fmt.Errorf("read the flow of a state: %w", err)
	}
	return Flow{Client: Client(client), Link: link}, nil
}

func (s *PostgresStore) ConsumeLogin(ctx context.Context, state, binding Hash, client Client, now time.Time) (string, string, error) {
	// One statement: two completions of the same state cannot both get its
	// verifier, and a wrong binding or client deletes nothing.
	var nonce, verifier string
	err := s.db.QueryRow(ctx,
		`DELETE FROM oidc_login
		WHERE state_hash = $1 AND binding_hash = $2 AND client = $3 AND expires_at > $4
		RETURNING nonce, code_verifier`,
		state[:], binding[:], string(client), now).Scan(&nonce, &verifier)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrInvalidState
	}
	if err != nil {
		return "", "", fmt.Errorf("use the login: %w", err)
	}
	return nonce, verifier, nil
}

func (s *PostgresStore) SaveLink(ctx context.Context, state Hash, link Link) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM oidc_link WHERE user_id = $1 AND expires_at <= now()`, link.UserID); err != nil {
		return fmt.Errorf("delete the expired links: %w", err)
	}
	_, err := s.db.Exec(ctx,
		`INSERT INTO oidc_link (state_hash, user_id, client, nonce, code_verifier, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		state[:], link.UserID, string(link.Client), link.Nonce, link.Verifier, link.ExpiresAt)
	if err != nil {
		return fmt.Errorf("insert the link: %w", err)
	}
	return nil
}

func (s *PostgresStore) ConsumeLink(ctx context.Context, state Hash, userID uuid.UUID, now time.Time) (string, string, error) {
	// One statement, as in ConsumeLogin: another user deletes nothing.
	var nonce, verifier string
	err := s.db.QueryRow(ctx,
		`DELETE FROM oidc_link
		WHERE state_hash = $1 AND user_id = $2 AND expires_at > $3
		RETURNING nonce, code_verifier`,
		state[:], userID, now).Scan(&nonce, &verifier)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrInvalidState
	}
	if err != nil {
		return "", "", fmt.Errorf("use the link: %w", err)
	}
	return nonce, verifier, nil
}
