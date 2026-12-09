package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// uniqueViolation is the PostgreSQL error code of a duplicate key.
const uniqueViolation = "23505"

// emailKey is the unique index on lower(email), from the migrations.
const emailKey = "user_account_email_key"

// Querier runs SQL: a *pgxpool.Pool in the service, a *pgx.Conn in tests.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PostgresStore keeps the accounts and the sessions in the tables
// user_account and user_session, as the role area_api.
type PostgresStore struct {
	db Querier
}

var _ Store = (*PostgresStore)(nil)

// NewPostgresStore returns a Store that runs its queries on db.
func NewPostgresStore(db Querier) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) CreateAccount(ctx context.Context, email, passwordHash string) (Account, error) {
	account := Account{Email: email}
	err := s.db.QueryRow(ctx,
		`INSERT INTO user_account (email, password_hash) VALUES ($1, $2) RETURNING id, created_at`,
		email, passwordHash,
	).Scan(&account.ID, &account.CreatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == emailKey {
		return Account{}, ErrEmailTaken
	}
	if err != nil {
		return Account{}, fmt.Errorf("insert account: %w", err)
	}
	return account, nil
}

func (s *PostgresStore) Credentials(ctx context.Context, email string) (Account, string, error) {
	var (
		account Account
		hash    string
	)
	err := s.db.QueryRow(ctx,
		`SELECT id, email, created_at, coalesce(password_hash, '')
		   FROM user_account
		  WHERE lower(email) = lower($1)`,
		email,
	).Scan(&account.ID, &account.Email, &account.CreatedAt, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, "", ErrNotFound
	}
	if err != nil {
		return Account{}, "", fmt.Errorf("select account: %w", err)
	}
	return account, hash, nil
}

func (s *PostgresStore) CreateSession(ctx context.Context, session Session) error {
	_, err := s.db.Exec(ctx,
		`INSERT INTO user_session (token_hash, user_id, created_at, last_seen_at) VALUES ($1, $2, $3, $4)`,
		session.TokenHash[:], session.Account.ID, session.CreatedAt, session.LastSeenAt,
	)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

func (s *PostgresStore) Session(ctx context.Context, tokenHash TokenHash) (Session, error) {
	session := Session{TokenHash: tokenHash}
	err := s.db.QueryRow(ctx,
		`SELECT s.created_at, s.last_seen_at, a.id, a.email, a.created_at
		   FROM user_session s
		   JOIN user_account a ON a.id = s.user_id
		  WHERE s.token_hash = $1`,
		tokenHash[:],
	).Scan(&session.CreatedAt, &session.LastSeenAt, &session.Account.ID, &session.Account.Email, &session.Account.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("select session: %w", err)
	}
	return session, nil
}

func (s *PostgresStore) TouchSession(ctx context.Context, tokenHash TokenHash, at time.Time) error {
	if _, err := s.db.Exec(ctx,
		`UPDATE user_session SET last_seen_at = $2 WHERE token_hash = $1`, tokenHash[:], at,
	); err != nil {
		return fmt.Errorf("update session: %w", err)
	}
	return nil
}

func (s *PostgresStore) DeleteSession(ctx context.Context, tokenHash TokenHash) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM user_session WHERE token_hash = $1`, tokenHash[:]); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}
