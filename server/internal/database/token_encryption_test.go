package database

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"area/server/internal/connectors"
	"area/server/internal/tokencrypt"
	"area/server/migrations"
)

// These tests check SEC-CRYPTO (#75, ADR 0027) on the real table: the
// connectors store the delegated tokens sealed, refuse a token altered or
// moved in the database, and tell a key they do not hold from an alteration;
// the database refuses a token in clear; and 00018 erases the tokens stored in
// clear before it.

// gitHubToken has the shape of a token of a GitHub OAuth App: gho_, 67686f5f
// in hexadecimal, is what the dump of SEC-CRYPTO.md looks for.
const gitHubToken = "gho_0123456789abcdefghijABCDEFGHIJ012345"

// tokenStore returns the store of the connectors, as area_connectors, sealing
// with the key of 32 bytes equal to key.
func tokenStore(t *testing.T, ctx context.Context, migratorConfig *pgx.ConnConfig, migrator *pgx.Conn, key byte) *connectors.PostgresStore {
	t.Helper()
	pool := rolePool(t, ctx, migrator, migratorConfig, envConnectorsURL, "area_connectors")
	return connectors.NewPostgresStore(pool, testCipher(t, key))
}

// subscriptionState reads the state of the subscription of user to service.
func subscriptionState(t *testing.T, ctx context.Context, migrator *pgx.Conn, user uuid.UUID, service string) string {
	t.Helper()
	var s string
	if err := migrator.QueryRow(ctx, "SELECT state FROM subscription WHERE user_id = $1 AND service = $2",
		user, service).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// The dump shows no token: neither its text, nor the hexadecimal of gho_.
func TestConnectorsStoreKeepsNoTokenInClear(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := tokenStore(t, ctx, migratorConfig, migrator, 1)
	owner := uuid.MustParse(ownerID)

	if _, err := store.Link(ctx, owner, "github", connectors.Tokens{Access: gitHubToken, Refresh: gitHubToken}); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := migrator.QueryRow(ctx, `SELECT encode(access_token, 'hex') || encode(refresh_token, 'hex')
		FROM subscription WHERE user_id = $1`, owner).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "67686f5f") || strings.Contains(stored, hex.EncodeToString([]byte(gitHubToken))) {
		t.Fatalf("the stored tokens show gho_: %s", stored)
	}
	if sub, err := store.Find(ctx, owner, "github"); err != nil || sub.TokenAltered || sub.Access.Reveal() != gitHubToken {
		t.Fatalf("Find() = altered %t, %v; want the token", sub.TokenAltered, err)
	}
}

// The criterion of SEC-CRYPTO: one byte changed in the database, and the
// token is refused. The subscription is read without it, so that the
// connectors pause it (ADR 0013).
func TestConnectorsStoreRefusesATokenWithOneByteChanged(t *testing.T) {
	// set_byte counts from 0: the 3rd byte is in the key id, which the key
	// still recognizes as its own; the 21st is in the ciphertext, past the
	// header and the nonce. Both are alterations (ADR 0027).
	for _, offset := range []int{2, 20} {
		t.Run(fmt.Sprintf("byte %d", offset+1), func(t *testing.T) {
			refuseOneByteChanged(t, offset)
		})
	}
}

// refuseOneByteChanged links GitHub, changes the byte at offset of the
// stored token, and checks that the token is refused and its subscription
// paused, then restored by a new link.
func refuseOneByteChanged(t *testing.T, offset int) {
	t.Helper()
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := tokenStore(t, ctx, migratorConfig, migrator, 1)
	owner := uuid.MustParse(ownerID)
	if _, err := store.Link(ctx, owner, "github", connectors.Tokens{Access: gitHubToken}); err != nil {
		t.Fatal(err)
	}

	if _, err := migrator.Exec(ctx, `UPDATE subscription SET access_token = set_byte(access_token, $2, get_byte(access_token, $2) # 1)
		WHERE user_id = $1 AND service = 'github'`, owner, offset); err != nil {
		t.Fatal(err)
	}

	sub, err := store.Find(ctx, owner, "github")
	if err != nil || !sub.TokenAltered || sub.Access.Reveal() != "" || sub.State != "active" {
		t.Fatalf("Find() = altered %t, token given %t, state %q, %v; want the subscription, altered, without its token",
			sub.TokenAltered, sub.Access.Reveal() != "", sub.State, err)
	}
	if paused, err := store.NeedsReconnect(ctx, owner, "github", sub); err != nil || !paused {
		t.Fatalf("NeedsReconnect = %t, %v; want the subscription paused", paused, err)
	}
	if got := subscriptionState(t, ctx, migrator, owner, "github"); got != "needs_reconnect" {
		t.Fatalf("state %q, want needs_reconnect", got)
	}

	// A new link writes a new sealed token, which opens.
	if _, err := store.Link(ctx, owner, "github", connectors.Tokens{Access: gitHubToken}); err != nil {
		t.Fatal(err)
	}
	if sub, err := store.Find(ctx, owner, "github"); err != nil || sub.TokenAltered || sub.Access.Reveal() != gitHubToken {
		t.Fatalf("Find() after a new link = altered %t, %v; want the token", sub.TokenAltered, err)
	}
}

// A sealed token copied into the row of another user is refused there:
// whoever can write in the database cannot hand a user the token of another.
func TestConnectorsStoreRefusesATokenMovedToAnotherUser(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	store := tokenStore(t, ctx, migratorConfig, migrator, 1)
	owner := uuid.MustParse(ownerID)
	other := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	if _, err := migrator.Exec(ctx, "INSERT INTO user_account (id, email) VALUES ($1, 'other@example.com')", other); err != nil {
		t.Fatal(err)
	}
	for user, token := range map[uuid.UUID]string{owner: gitHubToken, other: "gho_other"} {
		if _, err := store.Link(ctx, user, "github", connectors.Tokens{Access: token}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := migrator.Exec(ctx, `UPDATE subscription SET access_token =
		(SELECT access_token FROM subscription WHERE user_id = $1 AND service = 'github')
		WHERE user_id = $2 AND service = 'github'`, owner, other); err != nil {
		t.Fatal(err)
	}

	if sub, err := store.Find(ctx, other, "github"); err != nil || !sub.TokenAltered || sub.Access.Reveal() != "" {
		t.Fatalf("Find() of the other user = altered %t, token given %t, %v; want the moved token refused",
			sub.TokenAltered, sub.Access.Reveal() != "", err)
	}
	if sub, err := store.Find(ctx, owner, "github"); err != nil || sub.Access.Reveal() != gitHubToken {
		t.Fatalf("Find() of the owner: %v; want its own token", err)
	}
}

// Tokens sealed by a key that the connectors do not hold are an error of the
// connectors, not an alteration: no subscription is paused, and with the
// right key back, they open again.
func TestConnectorsStoreRefusesATokenOfAnotherKey(t *testing.T) {
	ctx, migratorConfig, migrator := migratedSchema(t)
	owner := uuid.MustParse(ownerID)
	if _, err := tokenStore(t, ctx, migratorConfig, migrator, 1).Link(ctx, owner, "github", connectors.Tokens{Access: gitHubToken}); err != nil {
		t.Fatal(err)
	}

	_, err := tokenStore(t, ctx, migratorConfig, migrator, 2).Find(ctx, owner, "github")
	if !errors.Is(err, tokencrypt.ErrUnknownKey) || errors.Is(err, connectors.ErrNotLinked) {
		t.Fatalf("Find() with another key: %v; want ErrUnknownKey", err)
	}
	if strings.Contains(err.Error(), gitHubToken) {
		t.Errorf("error %q quotes the token", err)
	}
	if got := subscriptionState(t, ctx, migrator, owner, "github"); got != "active" {
		t.Fatalf("state %q, want active: a wrong key pauses nothing", got)
	}
	if sub, err := tokenStore(t, ctx, migratorConfig, migrator, 1).Find(ctx, owner, "github"); err != nil || sub.Access.Reveal() != gitHubToken {
		t.Fatalf("Find() with the key back: %v; want the token", err)
	}
}

// The database refuses a token that is not sealed, whoever writes it: a bug
// of the connectors cannot store one in clear.
func TestTokenSchemaRefusesATokenInClear(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	sealed := make([]byte, tokencrypt.Overhead)
	sealed[0] = 1

	cases := []struct {
		name, column string
		value        []byte
		constraint   string
	}{
		{"a GitHub token", "access_token", []byte(gitHubToken), "subscription_access_token_sealed"},
		{"an empty token", "access_token", []byte{}, "subscription_access_token_sealed"},
		{"one byte short of a seal", "access_token", sealed[:tokencrypt.Overhead-1], "subscription_access_token_sealed"},
		{"a refresh token in clear", "refresh_token", []byte("1//refresh-token-of-google-in-clear-0000"), "subscription_refresh_token_sealed"},
		{"another version", "refresh_token", append([]byte{2}, sealed[1:]...), "subscription_refresh_token_sealed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := conn.Exec(ctx, "INSERT INTO subscription (user_id, service, "+tc.column+") VALUES ($1, 'github', $2)",
				ownerID, tc.value)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.ConstraintName != tc.constraint {
				t.Fatalf("got error %v, want a violation of %s", err, tc.constraint)
			}
		})
	}

	if _, err := conn.Exec(ctx, "INSERT INTO subscription (user_id, service, access_token) VALUES ($1, 'github', $2)",
		ownerID, sealed); err != nil {
		t.Fatalf("a value with the shape of a sealed token: %v", err)
	}
}

// 00018 erases the tokens stored in clear before it, and pauses their
// subscriptions until a new link; a subscription without a token is left as
// it is (ADR 0027).
func TestTokenMigrationErasesTheTokensInClear(t *testing.T) {
	ctx, connConfig := isolatedSchema(t)
	if _, err := Migrate(ctx, connConfig, migrationsUpTo(t, 17)); err != nil {
		t.Fatalf("migrate to 00017: %v", err)
	}
	conn := connect(t, ctx, connConfig)
	owner := uuid.MustParse(ownerID)
	reconnectedAt := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, sql := range []string{
		"INSERT INTO user_account (id, email) VALUES ($1, 'owner@example.com')",
		`INSERT INTO subscription (user_id, service, access_token, refresh_token, access_token_expires_at, reconnected_at)
			VALUES ($1, 'github', '\x67686f5f636c656172', '\x72742d636c656172', now() + interval '1 hour', $2)`,
		"INSERT INTO subscription (user_id, service, account) VALUES ($1, 'discord', '1572660253781262407')",
	} {
		args := []any{owner}
		if strings.Contains(sql, "reconnected_at") {
			args = append(args, reconnectedAt)
		}
		if _, err := conn.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	if _, err := Migrate(ctx, connConfig, migrations.FS); err != nil {
		t.Fatalf("migrate from 00017: %v", err)
	}

	var githubState string
	var access, refresh []byte
	var expiresAt, gotReconnectedAt *time.Time
	if err := conn.QueryRow(ctx, `SELECT state, access_token, refresh_token, access_token_expires_at, reconnected_at
		FROM subscription WHERE user_id = $1 AND service = 'github'`, owner).
		Scan(&githubState, &access, &refresh, &expiresAt, &gotReconnectedAt); err != nil {
		t.Fatal(err)
	}
	if githubState != "needs_reconnect" || access != nil || refresh != nil || expiresAt != nil ||
		gotReconnectedAt == nil || !gotReconnectedAt.Equal(reconnectedAt) {
		t.Fatalf("github: state %q, tokens kept %t %t, expiry %v, reconnected_at %v; want needs_reconnect, nothing kept, reconnected_at unchanged",
			githubState, access != nil, refresh != nil, expiresAt, gotReconnectedAt)
	}
	var discordState, account string
	if err := conn.QueryRow(ctx, "SELECT state, account FROM subscription WHERE user_id = $1 AND service = 'discord'",
		owner).Scan(&discordState, &account); err != nil {
		t.Fatal(err)
	}
	if discordState != "active" || account != "1572660253781262407" {
		t.Fatalf("discord: state %q, account %q; want it left active, with its server", discordState, account)
	}
}

// migrationsUpTo returns the migrations of server/migrations up to version,
// included: the schema as it was before a later migration.
func migrationsUpTo(t *testing.T, version int) fs.FS {
	t.Helper()
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	upTo := fstest.MapFS{}
	for _, entry := range entries {
		prefix, _, _ := strings.Cut(entry.Name(), "_")
		n, err := strconv.Atoi(prefix)
		if err != nil || n > version {
			continue
		}
		data, err := fs.ReadFile(migrations.FS, entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		upTo[entry.Name()] = &fstest.MapFile{Data: data}
	}
	return upTo
}
