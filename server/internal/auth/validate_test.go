package auth

import (
	"slices"
	"strings"
	"testing"
)

func TestValidEmail(t *testing.T) {
	// 64 + 1 + 189 = 254 characters, the maximum.
	longest := strings.Repeat("a", 64) + "@" + strings.Repeat("b", 185) + ".com"
	for email, want := range map[string]bool{
		"alice@example.com":           true,
		"Alice.Martin@Example.com":    true,
		"alice+area@example.com":      true,
		"élodie@exemple.fr":           true,
		longest:                       true,
		longest[1:] + "x":             true,
		"a" + longest:                 false, // 255 characters
		"":                            false,
		"alice":                       false,
		"alice@":                      false,
		"@example.com":                false,
		"Alice <alice@example.com>":   false,
		"<alice@example.com>":         false,
		" alice@example.com":          false,
		"alice@example.com ":          false,
		"alice@example.com, bob@b.fr": false,
	} {
		if got := validEmail(email); got != want {
			t.Errorf("validEmail(%q) = %t, want %t", email, got, want)
		}
	}
}

func TestValidateRegistrationCountsCodePoints(t *testing.T) {
	tests := map[string]struct {
		password string
		want     []Violation
	}{
		"8 ASCII characters":        {"12345678", nil},
		"7 characters of 2 bytes":   {strings.Repeat("é", 7), []Violation{{FieldPassword, RulePasswordTooShort}}},
		"8 characters of 2 bytes":   {strings.Repeat("é", 8), nil},
		"128 characters, 256 bytes": {strings.Repeat("é", 128), nil},
		"129 characters":            {strings.Repeat("a", 129), []Violation{{FieldPassword, RulePasswordTooLong}}},
		"empty":                     {"", []Violation{{FieldPassword, RulePasswordTooShort}}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := validateRegistration("alice@example.com", tc.password)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("got %v, want no error", err)
				}
				return
			}
			if err == nil || !slices.Equal(err.Violations, tc.want) {
				t.Fatalf("got %+v, want %+v", err, tc.want)
			}
		})
	}
}

func TestValidateRegistrationReportsEveryViolation(t *testing.T) {
	err := validateRegistration("not an address", "short")

	want := []Violation{{FieldEmail, RuleInvalidEmail}, {FieldPassword, RulePasswordTooShort}}
	if err == nil || !slices.Equal(err.Violations, want) {
		t.Fatalf("got %+v, want %+v", err, want)
	}
	if strings.Contains(err.Error(), "short") {
		t.Fatalf("the error repeats the password: %q", err.Error())
	}
}
