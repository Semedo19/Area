package database

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"area/server/internal/connectors"
	"area/server/internal/secret"
	"area/server/internal/tokencrypt"
)

// These tests check the rotation of the key of the delegated tokens (#107,
// ADR 0031) on the real table, as area_connectors: every token ends sealed
// with the current key, and nothing else of the subscriptions changes.

// otherUser is a second account, next to ownerID.
var otherUser = uuid.MustParse("00000000-0000-0000-0000-000000000002")

// rotatingStore returns the store of a rotation: it seals with the key of 32
// bytes equal to current, and opens those of previous too.
func rotatingStore(t *testing.T, ctx context.Context, migratorConfig *pgx.ConnConfig, migrator *pgx.Conn, current, previous byte) *connectors.PostgresStore {
	t.Helper()
	tokens, err := testCipher(t, current).WithPrevious(testCipher(t, previous).CurrentKey())
	if err != nil {
		t.Fatal(err)
	}
	return connectors.NewPostgresStore(rolePool(t, ctx, migrator, migratorConfig, envConnectorsURL, "area_connectors"), tokens)
}

// link records a subscription, or fails the test.
func link(t *testing.T, ctx context.Context, store *connectors.PostgresStore, user uuid.UUID, service string, tokens connectors.Tokens) {
	t.Helper()
	if _, err := store.Link(ctx, user, service, tokens); err != nil {
		t.Fatalf("Link(%s): %v", service, err)
	}
}

// withOtherUser creates the account otherUser.
func withOtherUser(t *testing.T, ctx context.Context, migrator *pgx.Conn) {
	t.Helper()
	if _, err := migrator.Exec(ctx, "INSERT INTO user_account (id, email) VALUES ($1, 'other@example.com')", otherUser); err != nil {
		t.Fatal(err)
	}
}

// storedSubscription is a row of subscription, tokens still sealed.
type storedSubscription struct {
	State                    string
	Access, Refresh          []byte
	ExpiresAt, ReconnectedAt *time.Time
	Account                  *string
}

func readSubscription(t *testing.T, ctx context.Context, migrator *pgx.Conn, user uuid.UUID, service string) storedSubscription {
	t.Helper()
	var s storedSubscription
	if err := migrator.QueryRow(ctx, `SELECT state, access_token, refresh_token, access_token_expires_at, reconnected_at, account
		FROM subscription WHERE user_id = $1 AND service = $2`, user, service).
		Scan(&s.State, &s.Access, &s.Refresh, &s.ExpiresAt, &s.ReconnectedAt, &s.Account); err != nil {
		t.Fatalf("read the subscription to %s: %v", service, err)
	}
	return s
}

func sameTime(a, b *time.Time) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Equal(*b)
}

// The criterion of #107: once the rotation is over, the new key alone opens
// every token, the old one opens none, and nothing else changed. A second
// run finds nothing to do.
func TestRotateKeySealsEveryTokenWithTheCurrentKey(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	withOtherUser(t, ctx, migrator)
	owner := uuid.MustParse(ownerID)
	links := []struct {
		user    uuid.UUID
		service string
		tokens  connectors.Tokens
	}{
		{owner, "github", connectors.Tokens{Access: gitHubToken}},
		{owner, "spotify", connectors.Tokens{Access: "at-1", Refresh: "rt-1", ExpiresAt: time.Now().Add(time.Hour)}},
		{owner, "discord", connectors.Tokens{Account: "1572660253781262407"}},
		{otherUser, "github", connectors.Tokens{Access: "gho_other"}},
	}
	old := tokenStore(t, ctx, migratorConfig, migrator, 1)
	before := make([]storedSubscription, len(links))
	for i, l := range links {
		link(t, ctx, old, l.user, l.service, l.tokens)
		before[i] = readSubscription(t, ctx, migrator, l.user, l.service)
	}
	store := rotatingStore(t, ctx, migratorConfig, migrator, 2, 1)

	done, err := store.RotateKey(ctx)

	// Discord holds no token (ADR 0019): it is not counted.
	if want := (connectors.Rotation{Resealed: 3}); err != nil || done != want {
		t.Fatalf("RotateKey() = %+v, %v; want %+v", done, err, want)
	}
	newKey := tokenStore(t, ctx, migratorConfig, migrator, 2)
	for i, l := range links {
		sub, err := newKey.Find(ctx, l.user, l.service)
		if err != nil || sub.TokenAltered || sub.Access.Reveal() != l.tokens.Access {
			t.Errorf("Find(%s) with the new key alone = altered %t, %v; want its token", l.service, sub.TokenAltered, err)
		}
		after := readSubscription(t, ctx, migrator, l.user, l.service)
		if after.State != before[i].State || !sameTime(after.ExpiresAt, before[i].ExpiresAt) ||
			!sameTime(after.ReconnectedAt, before[i].ReconnectedAt) || (after.Account == nil) != (before[i].Account == nil) {
			t.Errorf("%s: %+v became %+v; want only the tokens changed", l.service, before[i], after)
		}
		if l.tokens.Refresh != "" {
			refresh, err := testCipher(t, 2).Open(after.Refresh, tokencrypt.Place{UserID: l.user, Service: l.service, Column: tokencrypt.RefreshToken})
			if err != nil || refresh.Reveal() != l.tokens.Refresh {
				t.Errorf("%s: open the refresh token with the new key: %v", l.service, err)
			}
		}
	}
	if _, err := old.Find(ctx, owner, "github"); err == nil {
		t.Error("the old key still opens a token after the rotation")
	}

	if again, err := store.RotateKey(ctx); err != nil || again != (connectors.Rotation{}) {
		t.Errorf("second RotateKey() = %+v, %v; want nothing left to do", again, err)
	}
}

// Between the restart with both keys and the command, a renewal may seal the
// access token with the new key and keep the refresh token of the old one:
// the row still counts, and both end under the new key.
func TestRotateKeySealsARefreshTokenLeftUnderThePreviousKey(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	owner := uuid.MustParse(ownerID)
	seen := linkGoogle(t, ctx, tokenStore(t, ctx, migratorConfig, migrator, 1), owner)
	store := rotatingStore(t, ctx, migratorConfig, migrator, 2, 1)
	if _, renewed, err := store.Renew(ctx, owner, "google", seen, func(context.Context, secret.Value) (connectors.Tokens, error) {
		return connectors.Tokens{Access: "at-2"}, nil
	}); err != nil || !renewed {
		t.Fatalf("Renew() = %t, %v; want the token renewed", renewed, err)
	}

	done, err := store.RotateKey(ctx)

	if err != nil || done != (connectors.Rotation{Resealed: 1}) {
		t.Fatalf("RotateKey() = %+v, %v; want one subscription resealed", done, err)
	}
	row := readSubscription(t, ctx, migrator, owner, "google")
	for column, sealed := range map[tokencrypt.Column][]byte{tokencrypt.AccessToken: row.Access, tokencrypt.RefreshToken: row.Refresh} {
		want := map[tokencrypt.Column]string{tokencrypt.AccessToken: "at-2", tokencrypt.RefreshToken: "rt-1"}[column]
		got, err := testCipher(t, 2).Open(sealed, tokencrypt.Place{UserID: owner, Service: "google", Column: column})
		if err != nil || got.Reveal() != want {
			t.Errorf("%s with the new key = %q, %v; want %q", column, got.Reveal(), err, want)
		}
	}
}

// An altered token is refused by the rotation as by a run (ADR 0027): erased,
// its subscription paused. Left there, it would read as a token of an unknown
// key once the previous key is withdrawn. The others are sealed all the same.
func TestRotateKeyPausesTheSubscriptionOfAnAlteredToken(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	withOtherUser(t, ctx, migrator)
	owner := uuid.MustParse(ownerID)
	old := tokenStore(t, ctx, migratorConfig, migrator, 1)
	link(t, ctx, old, owner, "spotify", connectors.Tokens{Access: "at-1", Refresh: "rt-1", ExpiresAt: time.Now().Add(time.Hour)})
	link(t, ctx, old, otherUser, "github", connectors.Tokens{Access: gitHubToken})
	if _, err := migrator.Exec(ctx, `UPDATE subscription SET refresh_token = set_byte(refresh_token, 20, get_byte(refresh_token, 20) # 1)
		WHERE user_id = $1`, owner); err != nil {
		t.Fatal(err)
	}

	done, err := rotatingStore(t, ctx, migratorConfig, migrator, 2, 1).RotateKey(ctx)

	if want := (connectors.Rotation{Resealed: 1, Altered: 1}); err != nil || done != want {
		t.Fatalf("RotateKey() = %+v, %v; want %+v", done, err, want)
	}
	row := readSubscription(t, ctx, migrator, owner, "spotify")
	if row.State != "needs_reconnect" || row.Access != nil || row.Refresh != nil || row.ExpiresAt != nil {
		t.Errorf("altered subscription: state %q, tokens kept %t %t; want needs_reconnect without any token",
			row.State, row.Access != nil, row.Refresh != nil)
	}
	newKey := tokenStore(t, ctx, migratorConfig, migrator, 2)
	if sub, err := newKey.Find(ctx, owner, "spotify"); err != nil || sub.State != "needs_reconnect" {
		t.Errorf("Find() with the new key alone = %q, %v; want needs_reconnect, not an error", sub.State, err)
	}
	if sub, err := newKey.Find(ctx, otherUser, "github"); err != nil || sub.Access.Reveal() != gitHubToken {
		t.Errorf("Find() of the other user: %v; want its token", err)
	}
}

// A token of a key that is not configured is left byte for byte, its
// subscription active, and the outcome says which key is missing.
func TestRotateKeyLeavesTheTokensOfAnUnknownKey(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	withOtherUser(t, ctx, migrator)
	owner := uuid.MustParse(ownerID)
	link(t, ctx, tokenStore(t, ctx, migratorConfig, migrator, 3), owner, "github", connectors.Tokens{Access: gitHubToken})
	link(t, ctx, tokenStore(t, ctx, migratorConfig, migrator, 1), otherUser, "github", connectors.Tokens{Access: "gho_other"})
	before := readSubscription(t, ctx, migrator, owner, "github")

	done, err := rotatingStore(t, ctx, migratorConfig, migrator, 2, 1).RotateKey(ctx)

	want := connectors.Rotation{Resealed: 1, Remaining: 1, RemainingKeys: testCipher(t, 3).CurrentKey().ID()}
	if err != nil || done != want {
		t.Fatalf("RotateKey() = %+v, %v; want %+v", done, err, want)
	}
	after := readSubscription(t, ctx, migrator, owner, "github")
	if after.State != "active" || !bytes.Equal(after.Access, before.Access) {
		t.Errorf("state %q, token changed %t; want the row left as it was", after.State, !bytes.Equal(after.Access, before.Access))
	}
}

// The service runs during the rotation: a row that a renewal holds is waited
// for, then sealed with what the renewal wrote, never with what it replaced.
func TestRotateKeyWaitsForARenewalInProgress(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	owner := uuid.MustParse(ownerID)
	// A connectors service that still seals with the old key.
	old := tokenStore(t, ctx, migratorConfig, migrator, 1)
	seen := linkGoogle(t, ctx, old, owner)
	store := rotatingStore(t, ctx, migratorConfig, migrator, 2, 1)

	type result struct {
		done connectors.Rotation
		err  error
	}
	rotated := make(chan result, 1)
	if _, renewed, err := old.Renew(ctx, owner, "google", seen, func(context.Context, secret.Value) (connectors.Tokens, error) {
		go func() {
			done, err := store.RotateKey(ctx)
			rotated <- result{done, err}
		}()
		select {
		case got := <-rotated:
			t.Errorf("RotateKey() = %+v, %v during the renewal; want it to wait for the row", got.done, got.err)
			rotated <- got
		case <-time.After(300 * time.Millisecond):
		}
		return connectors.Tokens{Access: "at-2", Refresh: "rt-2"}, nil
	}); err != nil || !renewed {
		t.Fatalf("Renew() = %t, %v; want the token renewed", renewed, err)
	}

	if got := <-rotated; got.err != nil || got.done != (connectors.Rotation{Resealed: 1}) {
		t.Fatalf("RotateKey() = %+v, %v; want one subscription resealed", got.done, got.err)
	}
	if sub, err := tokenStore(t, ctx, migratorConfig, migrator, 2).Find(ctx, owner, "google"); err != nil || sub.Access.Reveal() != "at-2" {
		t.Fatalf("Find() with the new key = %q, %v; want the renewed token", sub.Access.Reveal(), err)
	}
}
