package database

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"area/server/internal/connectors"
	areanode "area/server/internal/node"
	"area/server/internal/secret"
	"area/server/internal/tokencrypt"
)

// These tests check the renewal of the delegated tokens (#82, ADR 0008) on
// the real table, as area_connectors: under the lock of the row, a refresh
// token is presented once, even by calls that start together, and what the
// service gives back is stored sealed.

// linkGoogle links Google for owner with an access token that expires soon,
// and returns the store and the subscription as Find reads it.
func linkGoogle(t *testing.T, ctx context.Context, store *connectors.PostgresStore, owner uuid.UUID) connectors.Subscription {
	t.Helper()
	tokens := connectors.Tokens{Access: "at-1", Refresh: "rt-1", ExpiresAt: time.Now().Add(30 * time.Second)}
	if _, err := store.Link(ctx, owner, "google", tokens); err != nil {
		t.Fatal(err)
	}
	seen, err := store.Find(ctx, owner, "google")
	if err != nil || !seen.Refreshable || seen.ExpiresAt.IsZero() {
		t.Fatalf("Find() = refreshable %t, expires %v, %v; want a refreshable token with its expiry",
			seen.Refreshable, seen.ExpiresAt, err)
	}
	return seen
}

// Calls that find the same token about to expire, together: the first one
// renews it, the others wait for the lock, then read the new token without
// presenting the refresh token again. The new tokens are stored sealed.
func TestConnectorsStoreRenewsATokenOnceUnderTheLock(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := tokenStore(t, ctx, migratorConfig, migrator, 1)
	owner := uuid.MustParse(ownerID)
	seen := linkGoogle(t, ctx, store, owner)
	expiresAt := time.Now().Add(time.Hour).Truncate(time.Microsecond)

	var presented atomic.Int32
	renew := func(_ context.Context, refresh secret.Value) (connectors.Tokens, error) {
		presented.Add(1)
		if refresh.Reveal() != "rt-1" {
			return connectors.Tokens{}, areanode.Permanent(areanode.CodeTokenRejected, "refresh token presented again")
		}
		// Long enough for every other call to wait for the lock.
		time.Sleep(200 * time.Millisecond)
		return connectors.Tokens{Access: "at-2", Refresh: "rt-2", ExpiresAt: expiresAt}, nil
	}

	const callers = 8
	var renewals atomic.Int32
	var wg sync.WaitGroup
	for range callers {
		wg.Go(func() {
			sub, renewed, err := store.Renew(ctx, owner, "google", seen, renew)
			if err != nil || sub.Access.Reveal() != "at-2" || !sub.ExpiresAt.Equal(expiresAt) || sub.State != "active" {
				t.Errorf("Renew() = %q, expires %v, %v; want at-2 until %v", sub.Access.Reveal(), sub.ExpiresAt, err, expiresAt)
			}
			if renewed {
				renewals.Add(1)
			}
		})
	}
	wg.Wait()
	if presented.Load() != 1 || renewals.Load() != 1 {
		t.Fatalf("refresh token presented %d times, %d renewals; want 1 and 1", presented.Load(), renewals.Load())
	}

	var access, refresh []byte
	var stored time.Time
	if err := migrator.QueryRow(ctx, `SELECT access_token, refresh_token, access_token_expires_at FROM subscription
		WHERE user_id = $1 AND service = 'google'`, owner).Scan(&access, &refresh, &stored); err != nil {
		t.Fatal(err)
	}
	if opened(t, access, owner, "google", tokencrypt.AccessToken) != "at-2" ||
		opened(t, refresh, owner, "google", tokencrypt.RefreshToken) != "rt-2" || !stored.Equal(expiresAt) {
		t.Fatalf("stored the expiry %v, want both new tokens until %v", stored, expiresAt)
	}
}

// A refresh without a new refresh token keeps the stored one (Google). The
// renewal changes the row: a refusal of the old token pauses nothing.
func TestConnectorsStoreKeepsTheRefreshTokenThatTheServiceKeeps(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := tokenStore(t, ctx, migratorConfig, migrator, 1)
	owner := uuid.MustParse(ownerID)
	seen := linkGoogle(t, ctx, store, owner)

	fresh, renewed, err := store.Renew(ctx, owner, "google", seen, func(context.Context, secret.Value) (connectors.Tokens, error) {
		return connectors.Tokens{Access: "at-2"}, nil
	})
	if err != nil || !renewed || fresh.Access.Reveal() != "at-2" || !fresh.ExpiresAt.IsZero() {
		t.Fatalf("Renew() = %q, renewed %t, expires %v, %v; want at-2 without expiry", fresh.Access.Reveal(), renewed, fresh.ExpiresAt, err)
	}
	var refresh []byte
	var expiresAt *time.Time
	if err := migrator.QueryRow(ctx, `SELECT refresh_token, access_token_expires_at FROM subscription
		WHERE user_id = $1 AND service = 'google'`, owner).Scan(&refresh, &expiresAt); err != nil {
		t.Fatal(err)
	}
	if opened(t, refresh, owner, "google", tokencrypt.RefreshToken) != "rt-1" || expiresAt != nil {
		t.Fatalf("stored expiry %v, want rt-1 kept and no expiry", expiresAt)
	}

	if paused, err := store.NeedsReconnect(ctx, owner, "google", seen); err != nil || paused {
		t.Fatalf("NeedsReconnect(old) = %t, %v; want false: the token was renewed since", paused, err)
	}
	if paused, err := store.NeedsReconnect(ctx, owner, "google", fresh); err != nil || !paused {
		t.Fatalf("NeedsReconnect(fresh) = %t, %v; want true", paused, err)
	}
}

// A call whose context ends once the service has renewed still records what
// the service gave: a single-use refresh token is spent, and losing the new
// one would leave the subscription to link again.
func TestConnectorsStoreRecordsARenewalAfterTheEndOfTheCall(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := tokenStore(t, ctx, migratorConfig, migrator, 1)
	owner := uuid.MustParse(ownerID)
	seen := linkGoogle(t, ctx, store, owner)

	callCtx, cancel := context.WithCancel(ctx)
	fresh, renewed, err := store.Renew(callCtx, owner, "google", seen, func(context.Context, secret.Value) (connectors.Tokens, error) {
		cancel()
		return connectors.Tokens{Access: "at-2", Refresh: "rt-2"}, nil
	})
	if err != nil || !renewed || fresh.Access.Reveal() != "at-2" {
		t.Fatalf("Renew() = %q, renewed %t, %v; want at-2 recorded", fresh.Access.Reveal(), renewed, err)
	}
	var access, refresh []byte
	if err := migrator.QueryRow(ctx, `SELECT access_token, refresh_token FROM subscription
		WHERE user_id = $1 AND service = 'google'`, owner).Scan(&access, &refresh); err != nil {
		t.Fatal(err)
	}
	if opened(t, access, owner, "google", tokencrypt.AccessToken) != "at-2" ||
		opened(t, refresh, owner, "google", tokencrypt.RefreshToken) != "rt-2" {
		t.Fatal("stored tokens are not the renewed ones")
	}
}

// A failed refresh writes nothing; a paused subscription, or one linked
// again since it was read, is not renewed.
func TestConnectorsStoreRenewsOnlyTheRowItRead(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := tokenStore(t, ctx, migratorConfig, migrator, 1)
	owner := uuid.MustParse(ownerID)
	seen := linkGoogle(t, ctx, store, owner)
	refused := areanode.Permanent(areanode.CodeTokenRejected, "invalid_grant")

	if _, renewed, err := store.Renew(ctx, owner, "google", seen, func(context.Context, secret.Value) (connectors.Tokens, error) {
		return connectors.Tokens{}, refused
	}); !errors.Is(err, refused) || renewed {
		t.Fatalf("Renew() = renewed %t, %v; want the error of the refresh", renewed, err)
	}
	if sub, err := store.Find(ctx, owner, "google"); err != nil || sub.Access.Reveal() != "at-1" {
		t.Fatalf("Find() after a failed refresh = %q, %v; want at-1", sub.Access.Reveal(), err)
	}

	never := func(context.Context, secret.Value) (connectors.Tokens, error) {
		t.Error("the refresh token was presented")
		return connectors.Tokens{}, nil
	}
	if _, err := store.Link(ctx, owner, "google", connectors.Tokens{Access: "at-linked", Refresh: "rt-linked"}); err != nil {
		t.Fatal(err)
	}
	if sub, renewed, err := store.Renew(ctx, owner, "google", seen, never); err != nil || renewed || sub.Access.Reveal() != "at-linked" {
		t.Fatalf("Renew() after a new link = %q, renewed %t, %v; want the new link as is", sub.Access.Reveal(), renewed, err)
	}

	linked, err := store.Find(ctx, owner, "google")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.NeedsReconnect(ctx, owner, "google", linked); err != nil {
		t.Fatal(err)
	}
	if sub, renewed, err := store.Renew(ctx, owner, "google", linked, never); err != nil || renewed || sub.State != "needs_reconnect" {
		t.Fatalf("Renew() of a paused subscription = %q, renewed %t, %v; want it paused, as is", sub.State, renewed, err)
	}
}

// A refresh token altered in the database is never presented: the
// subscription comes back without its token, TokenAltered set (ADR 0027).
func TestConnectorsStoreRefusesAnAlteredRefreshToken(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := tokenStore(t, ctx, migratorConfig, migrator, 1)
	owner := uuid.MustParse(ownerID)
	linkGoogle(t, ctx, store, owner)
	if _, err := migrator.Exec(ctx, `UPDATE subscription SET refresh_token = set_byte(refresh_token, 20, get_byte(refresh_token, 20) # 1)
		WHERE user_id = $1 AND service = 'google'`, owner); err != nil {
		t.Fatal(err)
	}
	seen, err := store.Find(ctx, owner, "google")
	if err != nil {
		t.Fatal(err)
	}

	sub, renewed, err := store.Renew(ctx, owner, "google", seen, func(context.Context, secret.Value) (connectors.Tokens, error) {
		t.Error("an altered refresh token was presented")
		return connectors.Tokens{}, nil
	})
	if err != nil || renewed || !sub.TokenAltered || sub.Access.Reveal() != "" {
		t.Fatalf("Renew() = renewed %t, altered %t, token given %t, %v; want the subscription, altered, without its token",
			renewed, sub.TokenAltered, sub.Access.Reveal() != "", err)
	}
	if paused, err := store.NeedsReconnect(ctx, owner, "google", sub); err != nil || !paused {
		t.Fatalf("NeedsReconnect = %t, %v; want the subscription paused", paused, err)
	}
}
