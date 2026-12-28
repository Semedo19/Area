package tokencrypt_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"area/server/internal/secret"
	"area/server/internal/tokencrypt"
)

// tokenCanary is the token of these tests: no error and no printed value may
// quote it.
const tokenCanary = "gho_canary0123456789abcdefghijklmnopqrs"

var (
	owner = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	other = uuid.MustParse("00000000-0000-0000-0000-000000000002")
	// at is where the tokens of these tests are stored.
	at = tokencrypt.Place{UserID: owner, Service: "github", Column: tokencrypt.AccessToken}
)

// testKey derives a key from KeySize bytes, all equal to b.
func testKey(t *testing.T, b byte) tokencrypt.Key {
	t.Helper()
	key, err := tokencrypt.NewKey(bytes.Repeat([]byte{b}, tokencrypt.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func seal(t *testing.T, c *tokencrypt.Cipher, token string, place tokencrypt.Place) []byte {
	t.Helper()
	sealed, err := c.Seal(secret.New(token), place)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	return sealed
}

// wantRefused checks that opening sealed at place fails with want, and that
// the error quotes neither the token nor its bytes.
func wantRefused(t *testing.T, c *tokencrypt.Cipher, sealed []byte, place tokencrypt.Place, want error) {
	t.Helper()
	got, err := c.Open(sealed, place)
	if !errors.Is(err, want) {
		t.Fatalf("Open() = %v, want %v", err, want)
	}
	if got.Reveal() != "" {
		t.Error("Open() gave a token with its error")
	}
	if strings.Contains(err.Error(), tokenCanary) || len(sealed) > 0 && strings.Contains(err.Error(), hex.EncodeToString(sealed)) {
		t.Errorf("error %q quotes the token", err)
	}
}

func TestSealThenOpenGivesTheToken(t *testing.T) {
	c := tokencrypt.New(testKey(t, 1))

	for _, place := range []tokencrypt.Place{at, {UserID: owner, Service: "google_calendar", Column: tokencrypt.RefreshToken}} {
		sealed := seal(t, c, tokenCanary, place)
		got, err := c.Open(sealed, place)
		if err != nil || got.Reveal() != tokenCanary {
			t.Fatalf("Open(Seal(token)) at %+v = %v; want the token", place, err)
		}
		if len(sealed) != len(tokenCanary)+tokencrypt.Overhead {
			t.Errorf("sealed %d bytes, want %d", len(sealed), len(tokenCanary)+tokencrypt.Overhead)
		}
	}
}

// The token does not appear in what is stored: neither its bytes, nor the
// prefix gho_ that the dump of SEC-CRYPTO.md looks for.
func TestSealHidesTheToken(t *testing.T) {
	sealed := seal(t, tokencrypt.New(testKey(t, 1)), tokenCanary, at)

	if bytes.Contains(sealed, []byte(tokenCanary)) || bytes.Contains(sealed, []byte("gho_")) {
		t.Fatalf("sealed %x holds the token", sealed)
	}
	if sealed[0] != 1 {
		t.Fatalf("sealed starts with %#x, want the version 0x01", sealed[0])
	}
}

// Each seal draws a new nonce: the same token sealed twice gives two
// different values, so the dump does not show which users share a token.
func TestSealDrawsANewNonceEachTime(t *testing.T) {
	c := tokencrypt.New(testKey(t, 1))

	if first, second := seal(t, c, tokenCanary, at), seal(t, c, tokenCanary, at); bytes.Equal(first, second) {
		t.Fatal("the same token sealed twice gives the same bytes")
	}
}

// The criterion of SEC-CRYPTO: whichever byte changes, the token is refused
// as altered, a byte of the key id included: the key that sealed it still
// opens it with its own id (ADR 0027).
func TestOpenRefusesEveryAlteredByte(t *testing.T) {
	c := tokencrypt.New(testKey(t, 1))
	sealed := seal(t, c, tokenCanary, at)

	for i := range sealed {
		altered := bytes.Clone(sealed)
		altered[i] ^= 0x01
		t.Run(fmt.Sprintf("byte %d", i), func(t *testing.T) {
			wantRefused(t, c, altered, at, tokencrypt.ErrAltered)
		})
	}
}

// The limit of ADR 0027: a key id changed together with another byte opens
// under no key, and reads as an unknown key. It is refused all the same.
func TestOpenTakesAKeyIDChangedWithAnotherByteForAnUnknownKey(t *testing.T) {
	c := tokencrypt.New(testKey(t, 1))
	altered := seal(t, c, tokenCanary, at)
	altered[2] ^= 0x01
	altered[20] ^= 0x01

	wantRefused(t, c, altered, at, tokencrypt.ErrUnknownKey)
}

// A sealed token copied to another user, another service or the other
// column does not open there.
func TestOpenRefusesATokenMovedToAnotherPlace(t *testing.T) {
	c := tokencrypt.New(testKey(t, 1))
	sealed := seal(t, c, tokenCanary, at)

	for name, place := range map[string]tokencrypt.Place{
		"another user":    {UserID: other, Service: "github", Column: tokencrypt.AccessToken},
		"another service": {UserID: owner, Service: "gitlab", Column: tokencrypt.AccessToken},
		"the refresh":     {UserID: owner, Service: "github", Column: tokencrypt.RefreshToken},
	} {
		t.Run(name, func(t *testing.T) { wantRefused(t, c, sealed, place, tokencrypt.ErrAltered) })
	}
}

// Bytes that are no sealed token are an alteration too: a token in clear, as
// stored before #75, a truncated one, nothing.
func TestOpenRefusesWhatIsNotASealedToken(t *testing.T) {
	c := tokencrypt.New(testKey(t, 1))
	sealed := seal(t, c, tokenCanary, at)

	for name, stored := range map[string][]byte{
		"a token in clear":         []byte(tokenCanary),
		"the header alone":         sealed[:5],
		"one byte short of a seal": sealed[:tokencrypt.Overhead-1],
		"nothing":                  {},
	} {
		t.Run(name, func(t *testing.T) { wantRefused(t, c, stored, at, tokencrypt.ErrAltered) })
	}
}

// A token sealed by another key is a configuration error, told apart from an
// alteration, and the error names the key it needs.
func TestOpenRefusesATokenOfAnotherKey(t *testing.T) {
	previous := testKey(t, 1)
	sealed := seal(t, tokencrypt.New(previous), tokenCanary, at)

	current := tokencrypt.New(testKey(t, 2))
	wantRefused(t, current, sealed, at, tokencrypt.ErrUnknownKey)
	if _, err := current.Open(sealed, at); !strings.Contains(err.Error(), previous.ID()) {
		t.Errorf("error %q does not name the key %s", err, previous.ID())
	}
}

// During a rotation (ADR 0031), the previous key opens what it sealed and
// seals nothing any more; an altered token is told apart as before.
func TestWithPreviousOpensWithBothKeysAndSealsWithTheCurrentOne(t *testing.T) {
	previous, current := testKey(t, 1), testKey(t, 2)
	old := seal(t, tokencrypt.New(previous), tokenCanary, at)

	c, err := tokencrypt.New(current).WithPrevious(previous)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.Open(old, at); err != nil || got.Reveal() != tokenCanary {
		t.Fatalf("Open(sealed with the previous key) = %v; want the token", err)
	}
	fresh := seal(t, c, tokenCanary, at)
	if !bytes.Equal(fresh[1:5], current.IDBytes()) || c.CurrentKey().ID() != current.ID() {
		t.Fatalf("sealed with the key %x, want the current one, %s", fresh[1:5], current.ID())
	}
	if got, err := tokencrypt.New(current).Open(fresh, at); err != nil || got.Reveal() != tokenCanary {
		t.Fatalf("Open() with the current key alone = %v; want the token", err)
	}

	for i := range old {
		altered := bytes.Clone(old)
		altered[i] ^= 0x01
		wantRefused(t, c, altered, at, tokencrypt.ErrAltered)
	}
	wantRefused(t, c, seal(t, tokencrypt.New(testKey(t, 3)), tokenCanary, at), at, tokencrypt.ErrUnknownKey)
}

// WithPrevious leaves the cipher it is called on as it was, and refuses a
// key whose id is taken: the id must tell which key sealed a token.
func TestWithPreviousRefusesTheCurrentKey(t *testing.T) {
	c := tokencrypt.New(testKey(t, 2))

	if _, err := c.WithPrevious(testKey(t, 2)); err == nil {
		t.Error("WithPrevious(the current key) was accepted")
	}
	if _, err := c.WithPrevious(testKey(t, 1)); err != nil {
		t.Fatal(err)
	}
	wantRefused(t, c, seal(t, tokencrypt.New(testKey(t, 1)), tokenCanary, at), at, tokencrypt.ErrUnknownKey)
}

// The format of version 1 keeps opening: tokens already stored must stay
// readable by the next versions of the code. The value was sealed once with
// the key of 32 bytes 0x07.
func TestOpenReadsTheFormatOfVersion1(t *testing.T) {
	const stored = "013f9283f7144ec5ab301c61f065ec951fed707c5f44e915d27458897952801808f9902d58ae0f21053a5cdfcc"
	sealed, err := hex.DecodeString(stored)
	if err != nil {
		t.Fatal(err)
	}
	got, err := tokencrypt.New(testKey(t, 7)).Open(sealed, at)
	if err != nil || got.Reveal() != "gho_version1" {
		t.Fatalf("Open(version 1) = %v; want gho_version1", err)
	}
}

func TestNewKeyRefusesAnotherSize(t *testing.T) {
	for _, size := range []int{0, 16, tokencrypt.KeySize - 1, tokencrypt.KeySize + 1, 64} {
		if _, err := tokencrypt.NewKey(make([]byte, size)); err == nil {
			t.Errorf("NewKey(%d bytes) accepted the key", size)
		}
	}
}

// The id of a key is the same at each start, differs from key to key, and is
// all that a printed key shows.
func TestKeyShowsItsIDAlone(t *testing.T) {
	first, again, second := testKey(t, 1), testKey(t, 1), testKey(t, 2)

	if first.ID() != again.ID() || first.ID() == second.ID() || len(first.ID()) != 8 {
		t.Fatalf("ids %s, %s, %s: want 8 hexadecimal characters, stable, one per key", first.ID(), again.ID(), second.ID())
	}
	printed := fmt.Sprintf("%v %+v %#v %s %d", first, first, first, first, first)
	if strings.Count(printed, first.ID()) != 5 || strings.Contains(printed, "0101") {
		t.Errorf("printed key %q, want its id alone", printed)
	}
}

func TestSealRefusesWhatItCannotBind(t *testing.T) {
	c := tokencrypt.New(testKey(t, 1))
	cases := map[string]struct {
		token string
		place tokencrypt.Place
	}{
		"an empty token":    {"", at},
		"an unknown column": {tokenCanary, tokencrypt.Place{UserID: owner, Service: "github", Column: "account"}},
		"an empty service":  {tokenCanary, tokencrypt.Place{UserID: owner, Column: tokencrypt.AccessToken}},
		"a NUL in service":  {tokenCanary, tokencrypt.Place{UserID: owner, Service: "git\x00hub", Column: tokencrypt.AccessToken}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if sealed, err := c.Seal(secret.New(tc.token), tc.place); err == nil {
				t.Fatalf("Seal() = %x, want an error", sealed)
			}
		})
	}
}
