// Package tokencrypt encrypts the delegated tokens of the subscriptions at
// rest (SEC-CRYPTO, ADR 0027): AES-256-GCM, with a key that only the
// connectors service holds, and each token bound to the place where it is
// stored.
//
// A sealed token is laid out as
//
//	version (1) | key id (4) | nonce (12) | ciphertext | tag (16)
//
// and its additional data are the version and the key id, then the user, the
// column and the service of the place: GCM authenticates them without
// encrypting them, so a sealed token moved to another row or column does not
// open.
package tokencrypt

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"area/server/internal/secret"
)

// KeySize is the size of the configured key, in bytes.
const KeySize = 32

const (
	// version is the first byte of every sealed token: the layout above. The
	// database refuses a token that does not start with it (migration 00018).
	version    byte = 1
	keyIDSize       = 4
	headerSize      = 1 + keyIDSize
	// Overhead is what sealing adds to a token: the header, the nonce and
	// the tag.
	Overhead = headerSize + 12 + 16
)

// The labels of HKDF: the configured key is never used as is, and the AES
// key and the key id each get their own (RFC 5869).
const (
	aesKeyLabel = "area/subscription-tokens/aes-256-gcm"
	keyIDLabel  = "area/subscription-tokens/key-id"
)

var (
	// ErrAltered is the answer to a sealed token that fails authentication:
	// a byte changed, its key id included, a token moved from another place,
	// an unknown version, or bytes too short to be a sealed token, a token in
	// clear included.
	ErrAltered = errors.New("the token was altered")
	// ErrUnknownKey is the answer to a token that no configured key opens,
	// and whose key id names none of them: most likely sealed by a key that
	// is not configured, a configuration error rather than an alteration.
	ErrUnknownKey = errors.New("the token was sealed with a key that is not configured")
)

// Key is a key of the tokens, derived from the configured one. Printed, it
// shows its id alone.
type Key struct {
	id   [keyIDSize]byte
	aead cipher.AEAD
}

// NewKey derives the key of the tokens from the KeySize random bytes of the
// configuration. Its error never quotes the bytes.
func NewKey(configured []byte) (Key, error) {
	if len(configured) != KeySize {
		return Key{}, fmt.Errorf("a key of the tokens is %d bytes long, got %d", KeySize, len(configured))
	}
	aesKey, err := hkdf.Key(sha256.New, configured, nil, aesKeyLabel, KeySize)
	if err != nil {
		return Key{}, fmt.Errorf("derive the AES key: %w", err)
	}
	id, err := hkdf.Key(sha256.New, configured, nil, keyIDLabel, keyIDSize)
	if err != nil {
		return Key{}, fmt.Errorf("derive the key id: %w", err)
	}
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return Key{}, fmt.Errorf("AES: %w", err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return Key{}, fmt.Errorf("GCM: %w", err)
	}
	return Key{id: [keyIDSize]byte(id), aead: aead}, nil
}

// ID returns the id of the key in hexadecimal, as the logs show it. It says
// nothing useful about the key.
func (k Key) ID() string {
	return hex.EncodeToString(k.id[:])
}

// IDBytes returns the id of the key as the header of a sealed token holds it,
// to look for the tokens of the key in the database.
func (k Key) IDBytes() []byte { return slices.Clone(k.id[:]) }

// Format shows the id of the key alone, whatever the fmt verb: the AEAD holds
// the expanded AES key.
func (k Key) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "tokencrypt.Key("+k.ID()+")")
}

// header returns the header of the tokens that k seals: the version, then
// the id of k.
func (k Key) header() []byte {
	return append([]byte{version}, k.id[:]...)
}

// open decrypts body, what follows the header of a sealed token, as k sealed
// it for at: with the header of k in the additional data.
func (k Key) open(body []byte, at Place) ([]byte, error) {
	return k.aead.Open(nil, nil, body, at.additionalData(k.header()))
}

// Column is a token column of the table subscription.
type Column string

// The columns that hold a sealed token (migration 00014).
const (
	AccessToken  Column = "access_token"
	RefreshToken Column = "refresh_token"
)

// Place is where a sealed token is stored: the subscription of one user to
// one service, and one of its columns. (user_id, service) is the unique key
// of the table, known before the row is written.
type Place struct {
	UserID  uuid.UUID
	Service string
	Column  Column
}

// check refuses a place whose additional data could be read two ways.
func (p Place) check() error {
	if p.Column != AccessToken && p.Column != RefreshToken {
		return fmt.Errorf("unknown token column %q", p.Column)
	}
	if p.Service == "" || strings.ContainsRune(p.Service, 0) {
		return fmt.Errorf("invalid service %q", p.Service)
	}
	return nil
}

// additionalData binds a sealed token to its header and its place. The user
// has a fixed size, and the column, from a closed list, ends with a NUL that
// no service holds.
func (p Place) additionalData(header []byte) []byte {
	ad := make([]byte, 0, len(header)+len(p.UserID)+len(p.Column)+1+len(p.Service))
	ad = append(ad, header...)
	ad = append(ad, p.UserID[:]...)
	ad = append(ad, p.Column...)
	ad = append(ad, 0)
	return append(ad, p.Service...)
}

// Cipher seals the tokens with its current key, and opens those sealed by
// one of its keys.
type Cipher struct {
	current Key
	keys    map[[keyIDSize]byte]Key
}

// New returns a Cipher that seals and opens with current.
func New(current Key) *Cipher {
	return &Cipher{current: current, keys: map[[keyIDSize]byte]Key{current.id: current}}
}

// WithPrevious returns a Cipher that seals with the current key of c, and
// also opens what previous sealed: the time of a rotation (ADR 0031). It
// refuses a previous key with the id of the current one, the same key or one
// chance in 2^32: the id would no longer tell which key sealed a token.
func (c *Cipher) WithPrevious(previous Key) (*Cipher, error) {
	if _, taken := c.keys[previous.id]; taken {
		return nil, fmt.Errorf("the previous key has the id of a key already in use: %s", previous.ID())
	}
	keys := maps.Clone(c.keys)
	keys[previous.id] = previous
	return &Cipher{current: c.current, keys: keys}, nil
}

// CurrentKey returns the key that seals.
func (c *Cipher) CurrentKey() Key { return c.current }

// Seal encrypts token for at, with the current key and a random nonce. An
// empty token is not sealed: the store keeps it NULL.
func (c *Cipher) Seal(token secret.Value, at Place) ([]byte, error) {
	if token.Reveal() == "" {
		return nil, errors.New("an empty token is not sealed")
	}
	if err := at.check(); err != nil {
		return nil, err
	}
	header := c.current.header()
	// The AEAD of NewGCMWithRandomNonce draws the nonce itself, and requires
	// an empty one here.
	return c.current.aead.Seal(header, nil, []byte(token.Reveal()), at.additionalData(header)), nil //nolint:gosec // G407: the nonce is random, drawn by the AEAD
}

// Open decrypts a token that Seal gave for at. It fails with ErrAltered or
// ErrUnknownKey, and its error never quotes the bytes of the token.
//
// The key id picks the key. When it names none, each key is tried with its
// own id in the header (ADR 0027): one that opens the token proves that
// only the id was changed, an alteration. A token that no key opens is an
// unknown key; so is, unavoidably, a token whose id and another byte were
// both changed.
func (c *Cipher) Open(sealed []byte, at Place) (secret.Value, error) {
	if err := at.check(); err != nil {
		return secret.Value{}, err
	}
	if len(sealed) < Overhead || sealed[0] != version {
		return secret.Value{}, ErrAltered
	}
	id, body := [keyIDSize]byte(sealed[1:headerSize]), sealed[headerSize:]
	if key, ok := c.keys[id]; ok {
		plain, err := key.open(body, at)
		if err != nil {
			return secret.Value{}, ErrAltered
		}
		return secret.New(string(plain)), nil
	}
	for _, key := range c.keys {
		if _, err := key.open(body, at); err == nil {
			return secret.Value{}, ErrAltered
		}
	}
	return secret.Value{}, fmt.Errorf("%w: key %x", ErrUnknownKey, id)
}
