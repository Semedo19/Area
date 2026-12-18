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
	"area/server/internal/tokencrypt"
)

// SubscriptionStore records the subscriptions with their tokens.
type SubscriptionStore interface {
	// Link creates the subscription of userID to service, or updates it, with
	// tokens, and returns its state: active.
	Link(ctx context.Context, userID uuid.UUID, service string, tokens Tokens) (string, error)
	// Find returns the subscription of userID to service, or ErrNotLinked
	// when the user never linked it. A token that cannot be decrypted
	// because it was altered sets TokenAltered; one sealed by a key that the
	// service does not hold is an error (ADR 0027).
	Find(ctx context.Context, userID uuid.UUID, service string) (Subscription, error)
	// NeedsReconnect pauses the subscription that Find returned as seen,
	// once its token was rejected, by the service or because it was altered
	// in the database: its state becomes needs_reconnect
	// (ADR 0008, ADR 0013), and it returns true. A subscription changed since
	// it was read, linked again or already paused, is left as is: false.
	NeedsReconnect(ctx context.Context, userID uuid.UUID, service string, seen Subscription) (bool, error)
	// Renew gives the subscription that Find returned as seen a new access
	// token, under a lock of its row (ADR 0008): only while the row is still
	// the one seen, it opens the refresh token, gives it to renew, writes what
	// renew returns, and reports true. A row changed since, renewed by another
	// call, linked again or paused, is returned as it is now, without calling
	// renew: false. An error of renew is returned as is, and writes nothing.
	Renew(ctx context.Context, userID uuid.UUID, service string, seen Subscription, renew RenewFunc) (Subscription, bool, error)
}

// RenewFunc trades a refresh token for new tokens at the service. An empty
// refresh token in what it returns keeps the old one.
type RenewFunc func(ctx context.Context, refresh secret.Value) (Tokens, error)

// ErrNotLinked is the answer of Find for a service that the user never
// linked.
var ErrNotLinked = errors.New("the service is not linked")

// Subscription is what the nodes of a service need of the Subscription of a
// user: never given to a node as is, but turned into its node.Call.
type Subscription struct {
	// State is active or needs_reconnect (ADR 0008).
	State string
	// Access is the delegated token of the user, empty for a service linked
	// without one, such as Discord, or when TokenAltered.
	Access secret.Value
	// TokenAltered reports a stored token that fails authentication: a byte
	// changed in the database, or a token moved from another row (ADR 0027).
	// Only a new link gives the Subscription a token again.
	TokenAltered bool
	// Account is the Discord server where the bot was added (ADR 0019),
	// empty for the other services.
	Account string
	// ExpiresAt is when the access token expires, zero when it does not.
	ExpiresAt time.Time
	// Refreshable reports a stored refresh token: Renew can give the
	// Subscription a new access token.
	Refreshable bool
	// version is the version of the row that Find read, which NeedsReconnect
	// compares: never the token itself, which is sealed anew at each link.
	version string
}

// Querier runs SQL: a *pgxpool.Pool in the service, a *pgx.Conn in tests.
type Querier interface {
	rowQuerier
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Begin(ctx context.Context) (pgx.Tx, error)
}

// rowQuerier reads one row: a Querier, or the transaction of Renew.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PostgresStore keeps the subscriptions in the table subscription, as the
// role area_connectors, the only one that reads and writes the tokens
// (00010, 00014). The tokens are sealed by tokens before they are written,
// and opened when they are read (ADR 0027).
type PostgresStore struct {
	db     Querier
	tokens *tokencrypt.Cipher
}

var _ SubscriptionStore = (*PostgresStore)(nil)

// NewPostgresStore returns a SubscriptionStore that runs its queries on db,
// and encrypts the tokens with tokens.
func NewPostgresStore(db Querier, tokens *tokencrypt.Cipher) *PostgresStore {
	return &PostgresStore{db: db, tokens: tokens}
}

// Link writes the subscription in one statement. A subscription that was to
// reconnect becomes active, and reconnected_at notes the end of its pause,
// which the scheduler reads (ADR 0010). Each token is sealed for its place,
// the user, the service and the column (ADR 0027). An empty token or account
// is stored NULL: linking again replaces them all, the Discord server
// included (ADR 0019).
func (s *PostgresStore) Link(ctx context.Context, userID uuid.UUID, service string, tokens Tokens) (string, error) {
	var expiresAt *time.Time
	if !tokens.ExpiresAt.IsZero() {
		expiresAt = &tokens.ExpiresAt
	}
	access, err := s.seal(tokens.Access, tokencrypt.Place{UserID: userID, Service: service, Column: tokencrypt.AccessToken})
	if err != nil {
		return "", err
	}
	refresh, err := s.seal(tokens.Refresh, tokencrypt.Place{UserID: userID, Service: service, Column: tokencrypt.RefreshToken})
	if err != nil {
		return "", err
	}
	var account *string
	if tokens.Account != "" {
		account = &tokens.Account
	}
	var state string
	err = s.db.QueryRow(ctx, `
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

// seal returns token sealed for at, or nil, stored NULL, for an empty token.
func (s *PostgresStore) seal(token string, at tokencrypt.Place) ([]byte, error) {
	if token == "" {
		return nil, nil
	}
	sealed, err := s.tokens.Seal(secret.New(token), at)
	if err != nil {
		return nil, fmt.Errorf("seal the %s: %w", at.Column, err)
	}
	return sealed, nil
}

// Find reads the subscription of one user to one service: the key
// (user_id, service) is unique, so a node never gets the token of another
// user nor of another service, and a token copied from another row does not
// open. An altered token gives the subscription without it, TokenAltered
// set, so that the caller can pause it; a token sealed by an unknown key is
// an error, which leaves the subscription as it is (ADR 0027).
func (s *PostgresStore) Find(ctx context.Context, userID uuid.UUID, service string) (Subscription, error) {
	sub, _, err := s.read(ctx, s.db, userID, service, "")
	return sub, err
}

// read reads the subscription of userID to service on db, the query ending
// with lock, and opens its access token. It also returns the refresh token,
// still sealed: only Renew opens it, when it uses it.
func (s *PostgresStore) read(ctx context.Context, db rowQuerier, userID uuid.UUID, service, lock string) (Subscription, []byte, error) {
	var state, version string
	var access, refresh []byte
	var expiresAt *time.Time
	var account *string
	err := db.QueryRow(ctx, `
		SELECT state, access_token, refresh_token, access_token_expires_at, account, xmin::text
		FROM subscription WHERE user_id = $1 AND service = $2 `+lock,
		userID, service).Scan(&state, &access, &refresh, &expiresAt, &account, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return Subscription{}, nil, ErrNotLinked
	}
	if err != nil {
		return Subscription{}, nil, fmt.Errorf("read the subscription: %w", err)
	}
	sub := Subscription{State: state, Refreshable: refresh != nil, version: version}
	if account != nil {
		sub.Account = *account
	}
	if expiresAt != nil {
		sub.ExpiresAt = *expiresAt
	}
	if access == nil {
		return sub, refresh, nil
	}
	sub.Access, err = s.tokens.Open(access, tokencrypt.Place{UserID: userID, Service: service, Column: tokencrypt.AccessToken})
	if errors.Is(err, tokencrypt.ErrAltered) {
		sub.TokenAltered = true
		return sub, refresh, nil
	}
	if err != nil {
		return Subscription{}, nil, fmt.Errorf("open the access token: %w", err)
	}
	return sub, refresh, nil
}

// NeedsReconnect writes needs_reconnect only while the row is the one that
// Find read: xmin, the transaction that wrote the row, changes with every
// UPDATE. If the user linked the service again during the call, even with the
// same Discord server, the new link stays active, and a row that another run
// already paused is not written again. Neither the token nor the account is
// compared: the token never goes back to the database, and an altered one
// is paused all the same.
func (s *PostgresStore) NeedsReconnect(ctx context.Context, userID uuid.UUID, service string, seen Subscription) (bool, error) {
	tag, err := s.db.Exec(ctx, `
		UPDATE subscription SET state = 'needs_reconnect'
		WHERE user_id = $1 AND service = $2 AND state = 'active' AND xmin::text = $3`,
		userID, service, seen.version)
	if err != nil {
		return false, fmt.Errorf("pause the subscription: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// renewRecordTimeout bounds the write and the commit of renewed tokens, which
// go on after the end of the context of the call: the service has renewed,
// and its answer must not be lost.
const renewRecordTimeout = 5 * time.Second

// Renew holds the lock of the row from its read to its write (ADR 0008): a
// call that waits for it reads the token renewed by the first, instead of
// presenting the refresh token again, which a service with single-use
// refresh tokens would take for a theft. The lock is held during the call to
// the service, which the bounded client of the connectors limits (#47).
//
// The row seen is told from the one locked by xmin, as in NeedsReconnect.
// A refresh token that fails authentication renews nothing: the subscription
// comes back with TokenAltered set, for the caller to pause it (ADR 0027).
func (s *PostgresStore) Renew(ctx context.Context, userID uuid.UUID, service string, seen Subscription, renew RenewFunc) (sub Subscription, renewed bool, err error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Subscription{}, false, fmt.Errorf("renew the token: %w", err)
	}
	defer func() {
		if !renewed {
			// ctx may have expired during the call to the service.
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	sub, sealed, err := s.read(ctx, tx, userID, service, "FOR UPDATE")
	if err != nil || sub.version != seen.version || sub.State != "active" || sealed == nil || sub.TokenAltered {
		return sub, false, err
	}
	refresh, err := s.tokens.Open(sealed, tokencrypt.Place{UserID: userID, Service: service, Column: tokencrypt.RefreshToken})
	if errors.Is(err, tokencrypt.ErrAltered) {
		sub.Access, sub.TokenAltered = secret.Value{}, true
		return sub, false, nil
	}
	if err != nil {
		return Subscription{}, false, fmt.Errorf("open the refresh token: %w", err)
	}

	tokens, err := renew(ctx, refresh)
	if err != nil {
		return Subscription{}, false, err
	}
	// The service has renewed: what it gave is recorded even if ctx ends now.
	// A refresh token used once is spent, and losing the new one would leave
	// the Subscription to link again.
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), renewRecordTimeout)
	defer cancel()
	sub, err = s.write(recordCtx, tx, userID, service, sub, tokens)
	if err != nil {
		return Subscription{}, false, err
	}
	if err := tx.Commit(recordCtx); err != nil {
		return Subscription{}, false, fmt.Errorf("renew the token: %w", err)
	}
	return sub, true, nil
}

// write stores the tokens that a refresh gave to sub, sealed, in tx, and
// returns sub with them. An empty refresh token keeps the stored one.
func (s *PostgresStore) write(ctx context.Context, tx pgx.Tx, userID uuid.UUID, service string, sub Subscription, tokens Tokens) (Subscription, error) {
	access, err := s.seal(tokens.Access, tokencrypt.Place{UserID: userID, Service: service, Column: tokencrypt.AccessToken})
	if err != nil {
		return Subscription{}, err
	}
	refresh, err := s.seal(tokens.Refresh, tokencrypt.Place{UserID: userID, Service: service, Column: tokencrypt.RefreshToken})
	if err != nil {
		return Subscription{}, err
	}
	var expiresAt *time.Time
	if !tokens.ExpiresAt.IsZero() {
		expiresAt = &tokens.ExpiresAt
	}
	err = tx.QueryRow(ctx, `
		UPDATE subscription SET
			access_token = $3,
			refresh_token = COALESCE($4, refresh_token),
			access_token_expires_at = $5
		WHERE user_id = $1 AND service = $2
		RETURNING xmin::text`,
		userID, service, access, refresh, expiresAt).Scan(&sub.version)
	if err != nil {
		return Subscription{}, fmt.Errorf("record the renewed token: %w", err)
	}
	sub.Access, sub.ExpiresAt = secret.New(tokens.Access), tokens.ExpiresAt
	return sub, nil
}
