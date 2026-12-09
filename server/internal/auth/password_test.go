package auth

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestHashPasswordThenVerify(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	for password, want := range map[string]bool{
		"correct horse battery":  true,
		"correct horse batterz":  false,
		"Correct horse battery":  false,
		"correct horse battery ": false,
	} {
		got, err := VerifyPassword(hash, password)
		if err != nil {
			t.Fatalf("VerifyPassword(%q): %v", password, err)
		}
		if got != want {
			t.Errorf("VerifyPassword(%q) = %t, want %t", password, got, want)
		}
	}
}

func TestHashPasswordWritesThePHCFormatWithTheCurrentParameters(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	const prefix = "$argon2id$v=19$m=19456,t=2,p=1$"
	if !strings.HasPrefix(hash, prefix) {
		t.Fatalf("hash = %q, want the prefix %q", hash, prefix)
	}
	if strings.Contains(hash, "correct horse battery") {
		t.Fatal("the hash contains the password")
	}
}

func TestHashPasswordDrawsANewSaltEachTime(t *testing.T) {
	first, err := HashPassword("same password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	second, err := HashPassword("same password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if first == second {
		t.Fatal("two hashes of the same password are equal: the salt is not random")
	}
}

func TestHashPasswordTruncatesNothing(t *testing.T) {
	// 128 code points, 256 bytes: far beyond the 72 bytes of bcrypt. Only
	// the last character differs.
	long := strings.Repeat("é", MaxPasswordLength)
	other := strings.Repeat("é", MaxPasswordLength-1) + "e"

	hash, err := HashPassword(long)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	match, err := VerifyPassword(hash, other)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if match {
		t.Fatal("a password that differs on its last character matches: the input is truncated")
	}
}

func TestVerifyPasswordReadsTheParametersOfTheHash(t *testing.T) {
	// A hash written with weaker parameters, as before a raise of the
	// current ones, still verifies.
	old := argonParams{memoryKiB: 64, passes: 1, lanes: 1}
	salt := []byte("0123456789abcdef")
	key := deriveKey("old password", salt, old)
	hash := "$argon2id$v=19$m=64,t=1,p=1$" +
		base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key)

	match, err := VerifyPassword(hash, "old password")
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !match {
		t.Fatal("a hash with other parameters does not verify")
	}
}

func TestVerifyPasswordRefusesAMalformedHash(t *testing.T) {
	salt := base64.RawStdEncoding.EncodeToString([]byte("0123456789abcdef"))
	key := base64.RawStdEncoding.EncodeToString(make([]byte, argonKeyLength))
	for name, hash := range map[string]string{
		"empty":                   "",
		"bcrypt":                  "$2a$10$abcdefghijklmnopqrstuuvwxyz0123456789abcdefghijklmno",
		"argon2i":                 "$argon2i$v=19$m=19456,t=2,p=1$" + salt + "$" + key,
		"other version":           "$argon2id$v=16$m=19456,t=2,p=1$" + salt + "$" + key,
		"missing key":             "$argon2id$v=19$m=19456,t=2,p=1$" + salt,
		"extra field":             "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$" + key + "$x",
		"text after parameters":   "$argon2id$v=19$m=19456,t=2,p=1x$" + salt + "$" + key,
		"no pass":                 "$argon2id$v=19$m=19456,t=0,p=1$" + salt + "$" + key,
		"no lane":                 "$argon2id$v=19$m=19456,t=2,p=0$" + salt + "$" + key,
		"memory below 8 per lane": "$argon2id$v=19$m=7,t=2,p=1$" + salt + "$" + key,
		"salt not base64":         "$argon2id$v=19$m=19456,t=2,p=1$!!!$" + key,
		"empty key":               "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$",
		"key of 16 bytes":         "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$" + salt,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := VerifyPassword(hash, "any password"); err == nil {
				t.Fatalf("VerifyPassword accepted %q", hash)
			}
		})
	}
}

// BenchmarkVerifyPassword measures the cost of a login, the figure that ADR
// 0020 weighs against the memory of the service:
//
//	go test -run '^$' -bench VerifyPassword -benchmem ./internal/auth
func BenchmarkVerifyPassword(b *testing.B) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		b.Fatalf("HashPassword: %v", err)
	}
	for b.Loop() {
		if _, err := VerifyPassword(hash, "correct horse battery"); err != nil {
			b.Fatalf("VerifyPassword: %v", err)
		}
	}
}
