package auth

import (
	"net/mail"
	"strings"
	"unicode/utf8"
)

// Limits of the contract on Credentials, in Unicode code points.
const (
	MinPasswordLength = 8
	MaxPasswordLength = 128
	MaxEmailLength    = 254
)

// Fields of a registration, named as in the request body.
const (
	FieldEmail    = "email"
	FieldPassword = "password"
)

// Rule is a registration rule that a request can break.
type Rule int

// Rules of a registration, each one a ValidationErrorCode of the contract.
const (
	RuleInvalidEmail Rule = iota + 1
	RulePasswordTooShort
	RulePasswordTooLong
)

// Violation is a rule broken by one field.
type Violation struct {
	Field string
	Rule  Rule
}

// ValidationError lists every rule that a registration breaks, not only the
// first one.
type ValidationError struct {
	Violations []Violation
}

func (e *ValidationError) Error() string {
	fields := make([]string, 0, len(e.Violations))
	for _, v := range e.Violations {
		fields = append(fields, v.Field)
	}
	return "invalid " + strings.Join(fields, " and ")
}

// validateRegistration checks the address and the password of a new account.
// It returns nil when both are valid.
func validateRegistration(email, password string) *ValidationError {
	var violations []Violation
	if !validEmail(email) {
		violations = append(violations, Violation{Field: FieldEmail, Rule: RuleInvalidEmail})
	}
	if rule, ok := passwordLengthRule(password); !ok {
		violations = append(violations, Violation{Field: FieldPassword, Rule: rule})
	}
	if violations == nil {
		return nil
	}
	return &ValidationError{Violations: violations}
}

// validEmail accepts a bare address of RFC 5322, as net/mail reads it, of at
// most MaxEmailLength characters: "a@example.com", not "A <a@example.com>"
// nor " a@example.com". Whether the mailbox exists is the job of the
// confirmation link (ADR 0030).
func validEmail(email string) bool {
	if utf8.RuneCountInString(email) > MaxEmailLength {
		return false
	}
	address, err := mail.ParseAddress(email)
	return err == nil && address.Name == "" && address.Address == email
}

// passwordLengthRule checks the length of a password, in code points, and
// returns the broken rule when it is out of bounds.
func passwordLengthRule(password string) (Rule, bool) {
	switch length := utf8.RuneCountInString(password); {
	case length < MinPasswordLength:
		return RulePasswordTooShort, false
	case length > MaxPasswordLength:
		return RulePasswordTooLong, false
	default:
		return 0, true
	}
}
