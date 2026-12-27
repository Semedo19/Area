package connectors

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"area/server/internal/tokencrypt"
)

// Rotation is the outcome of RotateKey, counted in Subscriptions.
type Rotation struct {
	// Resealed now hold their tokens sealed with the current key.
	Resealed int
	// Altered held a token that fails authentication: it was erased, and the
	// Subscription waits for a new link (ADR 0027).
	Altered int
	// Remaining still hold a token of another key once the rotation is over.
	// Only at zero can the previous key be withdrawn.
	Remaining int
	// RemainingKeys are the ids of those keys, separated by commas.
	RemainingKeys string
}

// notCurrentKey holds for a row with a token whose key id, bytes 2 to 5 of a
// sealed token (ADR 0027), is not the one given by the parameter $1. A NULL
// token has no key id, and does not count.
const notCurrentKey = `(substring(access_token FROM 2 FOR 4) <> $1 OR substring(refresh_token FROM 2 FOR 4) <> $1)`

// RotateKey seals with the current key every stored token that another key
// sealed (ADR 0031). It runs next to the connectors service: each row is
// read and written under its lock, in its own transaction, so that a renewal
// or a new link waits instead of being overwritten. Stopped halfway, it goes
// on where it was at the next run.
//
// An altered token is erased and its Subscription paused, as at its first
// use: left in place, it would read as a token of an unknown key once the
// previous key is withdrawn. A token of a key that is not configured is left
// as it is, and counted in Remaining.
func (s *PostgresStore) RotateKey(ctx context.Context) (Rotation, error) {
	var done Rotation
	var last rowKey
	for {
		next, outcome, err := s.rotateNext(ctx, last)
		if err != nil {
			return done, err
		}
		switch outcome {
		case noRowLeft:
			done.Remaining, done.RemainingKeys, err = s.otherKeys(ctx)
			return done, err
		case rowResealed:
			done.Resealed++
		case rowAltered:
			done.Altered++
		case rowOfUnknownKey:
			// Counted at the end, by otherKeys.
		}
		last = next
	}
}

// rowKey is the unique key of the table subscription, in the order of which
// RotateKey goes through it.
type rowKey struct {
	userID  uuid.UUID
	service string
}

// rowOutcome is what rotateNext did.
type rowOutcome int

const (
	noRowLeft rowOutcome = iota
	rowResealed
	rowAltered
	rowOfUnknownKey
)

// rotateNext handles the first row after last that holds a token of another
// key than the current one.
func (s *PostgresStore) rotateNext(ctx context.Context, last rowKey) (next rowKey, outcome rowOutcome, err error) {
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var access, refresh []byte
		err := tx.QueryRow(ctx, `
			SELECT user_id, service, access_token, refresh_token FROM subscription
			WHERE `+notCurrentKey+` AND (user_id, service) > ($2, $3)
			ORDER BY user_id, service LIMIT 1 FOR UPDATE`,
			s.tokens.CurrentKey().IDBytes(), last.userID, last.service).Scan(&next.userID, &next.service, &access, &refresh)
		if errors.Is(err, pgx.ErrNoRows) {
			outcome = noRowLeft
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the next subscription: %w", err)
		}
		outcome, err = s.rotateRow(ctx, tx, next, access, refresh)
		return err
	})
	return next, outcome, err
}

// rotateRow writes the tokens of the row key, access and refresh, sealed
// with the current key.
func (s *PostgresStore) rotateRow(ctx context.Context, tx pgx.Tx, key rowKey, access, refresh []byte) (rowOutcome, error) {
	newAccess, accessErr := s.reseal(access, tokencrypt.Place{UserID: key.userID, Service: key.service, Column: tokencrypt.AccessToken})
	newRefresh, refreshErr := s.reseal(refresh, tokencrypt.Place{UserID: key.userID, Service: key.service, Column: tokencrypt.RefreshToken})
	err := errors.Join(accessErr, refreshErr)
	switch {
	case errors.Is(err, tokencrypt.ErrAltered):
		// As migration 00018 did for the tokens in clear.
		_, err = tx.Exec(ctx, `
			UPDATE subscription SET state = 'needs_reconnect',
				access_token = NULL, refresh_token = NULL, access_token_expires_at = NULL
			WHERE user_id = $1 AND service = $2`, key.userID, key.service)
		if err != nil {
			return noRowLeft, fmt.Errorf("pause a subscription: %w", err)
		}
		return rowAltered, nil
	case errors.Is(err, tokencrypt.ErrUnknownKey):
		return rowOfUnknownKey, nil
	case err != nil:
		return noRowLeft, err
	}
	_, err = tx.Exec(ctx, "UPDATE subscription SET access_token = $3, refresh_token = $4 WHERE user_id = $1 AND service = $2",
		key.userID, key.service, newAccess, newRefresh)
	if err != nil {
		return noRowLeft, fmt.Errorf("write the resealed tokens: %w", err)
	}
	return rowResealed, nil
}

// reseal opens sealed, stored at the place at, with any configured key, and
// seals it with the current one. A NULL token stays NULL.
func (s *PostgresStore) reseal(sealed []byte, at tokencrypt.Place) ([]byte, error) {
	if sealed == nil {
		return nil, nil
	}
	token, err := s.tokens.Open(sealed, at)
	if err != nil {
		return nil, fmt.Errorf("open the %s: %w", at.Column, err)
	}
	return s.seal(token.Reveal(), at)
}

// otherKeys counts the rows that hold a token of another key than the
// current one, and lists the ids of those keys. Read from the table once the
// rotation is over, it also sees a token that a connectors service without
// the new key wrote in the meantime.
func (s *PostgresStore) otherKeys(ctx context.Context) (rows int, keys string, err error) {
	err = s.db.QueryRow(ctx, `
		SELECT count(DISTINCT id), COALESCE(string_agg(DISTINCT encode(key_id, 'hex'), ', '), '')
		FROM subscription,
			LATERAL (VALUES (substring(access_token FROM 2 FOR 4)), (substring(refresh_token FROM 2 FOR 4))) token (key_id)
		WHERE key_id <> $1`, s.tokens.CurrentKey().IDBytes()).Scan(&rows, &keys)
	if err != nil {
		return 0, "", fmt.Errorf("count the tokens of the other keys: %w", err)
	}
	return rows, keys, nil
}
