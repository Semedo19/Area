package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// uniqueViolation is the PostgreSQL error code of a duplicate key.
const uniqueViolation = "23505"

// Unique keys of an external identity: its primary key (issuer, subject), and
// one identity per account and issuer.
const (
	identityKey        = "user_identity_pkey"
	accountIdentityKey = "user_identity_user_id_issuer_key"
)

// violates reports whether err is a duplicate of the unique key named key.
func violates(err error, key string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == key
}

// Querier runs SQL: a *pgxpool.Pool in the service, a *pgx.Conn in tests.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PostgresStore keeps the accounts, their confirmation links and the sessions
// in the tables user_account, account_confirmation and user_session, as the
// role area_api.
type PostgresStore struct {
	db Querier
}

var _ Store = (*PostgresStore)(nil)

// NewPostgresStore returns a Store that runs its queries on db.
func NewPostgresStore(db Querier) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) Register(ctx context.Context, email, passwordHash string, confirmation Confirmation) (Account, error) {
	// One statement, so one transaction: an account is never left without a
	// link. No row comes back when the address belongs to a confirmed account:
	// the condition of the update leaves it as it is.
	account := Account{Email: email}
	err := s.db.QueryRow(ctx,
		`WITH account AS (
		     INSERT INTO user_account AS a (email, password_hash) VALUES ($1, $2)
		     ON CONFLICT (lower(email)) DO UPDATE
		        SET email = EXCLUDED.email, password_hash = EXCLUDED.password_hash, created_at = EXCLUDED.created_at
		      WHERE a.confirmed_at IS NULL
		     RETURNING id, created_at
		 ), confirmation AS (
		     INSERT INTO account_confirmation (user_id, token_hash, expires_at) SELECT id, $3, $4 FROM account
		     ON CONFLICT (user_id) DO UPDATE
		        SET token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at
		 )
		 SELECT id, created_at FROM account`,
		email, passwordHash, confirmation.TokenHash[:], confirmation.ExpiresAt,
	).Scan(&account.ID, &account.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrEmailTaken
	}
	if err != nil {
		return Account{}, fmt.Errorf("insert account: %w", err)
	}
	return account, nil
}

func (s *PostgresStore) PasswordToConfirm(ctx context.Context, tokenHash TokenHash, now time.Time) (string, error) {
	var hash string
	err := s.db.QueryRow(ctx,
		`SELECT coalesce(a.password_hash, '')
		   FROM user_account a
		   JOIN account_confirmation c ON c.user_id = a.id
		  WHERE c.token_hash = $1 AND c.expires_at > $2 AND a.confirmed_at IS NULL`,
		tokenHash[:], now,
	).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("select password to confirm: %w", err)
	}
	return hash, nil
}

func (s *PostgresStore) ConfirmAccount(ctx context.Context, tokenHash TokenHash, now time.Time) error {
	// The account is locked first, then its link, in the order of Register:
	// the two cannot deadlock. When a registration replaces the account
	// meanwhile, the link is read again once it commits: its hash has
	// changed, nothing is deleted, and the old link does not confirm the new
	// password.
	tag, err := s.db.Exec(ctx,
		`WITH account AS (
		     SELECT a.id
		       FROM user_account a
		       JOIN account_confirmation c ON c.user_id = a.id
		      WHERE c.token_hash = $1 AND c.expires_at > $2 AND a.confirmed_at IS NULL
		        FOR NO KEY UPDATE OF a
		 ), used AS (
		     DELETE FROM account_confirmation c
		      USING account
		      WHERE c.user_id = account.id AND c.token_hash = $1
		     RETURNING c.user_id
		 )
		 UPDATE user_account a SET confirmed_at = $2 FROM used WHERE a.id = used.user_id`,
		tokenHash[:], now,
	)
	if err != nil {
		return fmt.Errorf("confirm account: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ReplaceConfirmation(ctx context.Context, email string, confirmation Confirmation) (string, error) {
	var address string
	err := s.db.QueryRow(ctx,
		`WITH account AS (
		     SELECT id, email FROM user_account WHERE lower(email) = lower($1) AND confirmed_at IS NULL
		 ), confirmation AS (
		     INSERT INTO account_confirmation (user_id, token_hash, expires_at) SELECT id, $2, $3 FROM account
		     ON CONFLICT (user_id) DO UPDATE
		        SET token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at
		 )
		 SELECT email FROM account`,
		email, confirmation.TokenHash[:], confirmation.ExpiresAt,
	).Scan(&address)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("upsert confirmation: %w", err)
	}
	return address, nil
}

func (s *PostgresStore) Credentials(ctx context.Context, email string) (Credentials, error) {
	var found Credentials
	err := s.db.QueryRow(ctx,
		`SELECT id, email, created_at, coalesce(password_hash, ''), confirmed_at IS NOT NULL
		   FROM user_account
		  WHERE lower(email) = lower($1)`,
		email,
	).Scan(&found.Account.ID, &found.Account.Email, &found.Account.CreatedAt, &found.PasswordHash, &found.Confirmed)
	if errors.Is(err, pgx.ErrNoRows) {
		return Credentials{}, ErrNotFound
	}
	if err != nil {
		return Credentials{}, fmt.Errorf("select account: %w", err)
	}
	return found, nil
}

func (s *PostgresStore) AccountByIdentity(ctx context.Context, issuer, subject string) (Account, error) {
	var account Account
	err := s.db.QueryRow(ctx,
		`SELECT a.id, a.email, a.created_at
		   FROM user_identity i
		   JOIN user_account a ON a.id = i.user_id
		  WHERE i.issuer = $1 AND i.subject = $2`,
		issuer, subject,
	).Scan(&account.ID, &account.Email, &account.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("select account of identity: %w", err)
	}
	return account, nil
}

func (s *PostgresStore) CreateAccountWithIdentity(ctx context.Context, identity Identity) (Account, error) {
	// One statement, so one transaction: an account is never left without
	// the identity that is its only way to log in. No row comes back when the
	// address belongs to a confirmed account, as in Register. One never
	// confirmed is locked before its link, in the order of ConfirmAccount. A
	// new link that commits meanwhile may escape the deletion: it confirms
	// nothing, since the account is confirmed.
	account := Account{Email: identity.Email}
	err := s.db.QueryRow(ctx,
		`WITH account AS (
		     INSERT INTO user_account AS a (email, confirmed_at) VALUES ($3, now())
		     ON CONFLICT (lower(email)) DO UPDATE
		        SET email = EXCLUDED.email, password_hash = NULL, created_at = EXCLUDED.created_at,
		            confirmed_at = EXCLUDED.confirmed_at
		      WHERE a.confirmed_at IS NULL
		     RETURNING id, created_at
		 ), confirmation AS (
		     DELETE FROM account_confirmation c USING account WHERE c.user_id = account.id
		 ), identity AS (
		     INSERT INTO user_identity (issuer, subject, user_id) SELECT $1, $2, id FROM account
		 )
		 SELECT id, created_at FROM account`,
		identity.Issuer, identity.Subject, identity.Email,
	).Scan(&account.ID, &account.CreatedAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Account{}, ErrEmailTaken
	case violates(err, identityKey):
		return Account{}, ErrIdentityTaken
	case err != nil:
		return Account{}, fmt.Errorf("insert account with identity: %w", err)
	}
	return account, nil
}

func (s *PostgresStore) HasIdentity(ctx context.Context, userID uuid.UUID, issuer string) (bool, error) {
	var linked bool
	err := s.db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM user_identity WHERE user_id = $1 AND issuer = $2)`, userID, issuer).Scan(&linked)
	if err != nil {
		return false, fmt.Errorf("select identity of account: %w", err)
	}
	return linked, nil
}

func (s *PostgresStore) LinkIdentity(ctx context.Context, userID uuid.UUID, identity Identity) error {
	_, err := s.db.Exec(ctx,
		`INSERT INTO user_identity (issuer, subject, user_id) VALUES ($1, $2, $3)`,
		identity.Issuer, identity.Subject, userID)
	switch {
	case violates(err, identityKey):
		return ErrIdentityTaken
	case violates(err, accountIdentityKey):
		return ErrAccountLinked
	case err != nil:
		return fmt.Errorf("insert identity: %w", err)
	}
	return nil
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
