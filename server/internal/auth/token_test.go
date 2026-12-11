package auth

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestNewTokenIsUnpaddedBase64URLOf32Bytes(t *testing.T) {
	token, hash, err := newToken()
	if err != nil {
		t.Fatalf("newToken: %v", err)
	}

	if len(token) != 43 || strings.ContainsAny(token, "+/=") {
		t.Fatalf("token = %q, want 43 characters of unpadded base64url", token)
	}
	got, ok := hashToken(token)
	if !ok || got != hash {
		t.Fatal("hashToken of a new token does not give its hash")
	}
}

func TestNewTokenDrawsADifferentTokenEachTime(t *testing.T) {
	first, _, err := newToken()
	if err != nil {
		t.Fatalf("newToken: %v", err)
	}
	second, _, err := newToken()
	if err != nil {
		t.Fatalf("newToken: %v", err)
	}
	if first == second {
		t.Fatal("two tokens are equal")
	}
}

func TestHashTokenRefusesWhatCannotBeAToken(t *testing.T) {
	for name, token := range map[string]string{
		"empty":         "",
		"not base64url": "not a token, not at all, really not a token!",
		"16 bytes":      base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
		"33 bytes":      base64.RawURLEncoding.EncodeToString(make([]byte, 33)),
		"padded":        base64.URLEncoding.EncodeToString(make([]byte, tokenBytes)),
	} {
		t.Run(name, func(t *testing.T) {
			if _, ok := hashToken(token); ok {
				t.Fatalf("hashToken accepted %q", token)
			}
		})
	}
}
