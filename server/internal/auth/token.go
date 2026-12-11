package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

// tokenBytes is the size of a session token: 32 random bytes (ADR 0008).
const tokenBytes = 32

// TokenHash is the SHA-256 of a session token, the only form the database
// keeps.
type TokenHash [sha256.Size]byte

// newToken draws a session token. The client gets the token, in unpadded
// base64url (43 characters, safe in a cookie and a header); the database gets
// its hash.
func newToken() (string, TokenHash, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", TokenHash{}, fmt.Errorf("draw a session token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), sha256.Sum256(raw), nil
}

// hashToken returns the hash of a token sent by a client, and false when it
// cannot be one of ours: no lookup is then needed.
func hashToken(token string) (TokenHash, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != tokenBytes {
		return TokenHash{}, false
	}
	return sha256.Sum256(raw), true
}
