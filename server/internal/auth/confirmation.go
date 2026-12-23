package auth

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ConfirmationLifetime is how long a confirmation link works (ADR 0030).
const ConfirmationLifetime = 24 * time.Hour

// Language is a language of the e-mails sent to the users.
type Language string

// Languages of the clients. French is the default, as in the web client.
const (
	French  Language = "fr"
	English Language = "en"
)

// Confirmation is the confirmation link of an account, as the database keeps
// it: a new one replaces the previous one of the account.
type Confirmation struct {
	TokenHash TokenHash
	ExpiresAt time.Time
}

// ConfirmationMail is the e-mail that carries a confirmation link.
type ConfirmationMail struct {
	// To is the address of the account.
	To string
	// Token is the token of the link, in clear: it exists nowhere else, and
	// must never reach the logs.
	Token    string
	Language Language
}

// Mailer sends the confirmation links. SendConfirmation returns once the
// message is accepted, or given up.
type Mailer interface {
	SendConfirmation(ctx context.Context, mail ConfirmationMail) error
}

// Background runs a task after the answer to the request, and logs its error
// under name. The context of the task is not the one of the request.
type Background interface {
	Add(name string, task func(context.Context) error)
}

// ConfirmAccount confirms the account of the link that carries token, for the
// person who chose its password. The link works once: ErrInvalidConfirmation
// answers a token already used, as well as an unknown, replaced, expired or
// malformed one.
//
// A wrong password gives ErrInvalidCredentials and keeps the link. Without
// this check, the owner of an address could confirm, by opening a link they
// asked for, the account that someone else registered with it, whose password
// they do not know (ADR 0030).
func (s *Service) ConfirmAccount(ctx context.Context, token, password string) error {
	hash, ok := hashToken(token)
	if !ok {
		return ErrInvalidConfirmation
	}
	now := s.now()
	passwordHash, err := s.store.PasswordToConfirm(ctx, hash, now)
	if errors.Is(err, ErrNotFound) {
		return ErrInvalidConfirmation
	}
	if err != nil {
		return fmt.Errorf("read the password to confirm: %w", err)
	}
	// Out of the bounds of a registration, the password cannot be right: it
	// is refused without being hashed, as by Login.
	if _, ok := passwordLengthRule(password); !ok {
		return ErrInvalidCredentials
	}
	match, err := s.verify(ctx, passwordHash, password)
	if err != nil {
		return err
	}
	if !match {
		return ErrInvalidCredentials
	}
	// A registration that replaces the account meanwhile replaces its link
	// too: this one is then refused, and never confirms another password than
	// the one just checked.
	err = s.store.ConfirmAccount(ctx, hash, now)
	if errors.Is(err, ErrNotFound) {
		return ErrInvalidConfirmation
	}
	return wrap("confirm account", err)
}

// ResendConfirmation sends a new link to the account of email, if it is not
// confirmed yet; the previous link stops working. It tells the caller nothing
// of the account, not even through its duration: everything, the lookup
// included, runs in the background.
func (s *Service) ResendConfirmation(email string, language Language) {
	// An address that registration would refuse has no account. PostgreSQL
	// rejects some of them (a NUL byte).
	if !validEmail(email) {
		return
	}
	s.background.Add("resend the confirmation link", func(ctx context.Context) error {
		token, confirmation, err := s.newConfirmation()
		if err != nil {
			return err
		}
		address, err := s.store.ReplaceConfirmation(ctx, email, confirmation)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("replace the confirmation link: %w", err)
		}
		return s.mailer.SendConfirmation(ctx, ConfirmationMail{To: address, Token: token, Language: language})
	})
}

// sendConfirmation sends the link of a new account in the background: the
// account exists whatever happens to the message, and ResendConfirmation
// sends another one.
func (s *Service) sendConfirmation(mail ConfirmationMail) {
	s.background.Add("send the confirmation link", func(ctx context.Context) error {
		return s.mailer.SendConfirmation(ctx, mail)
	})
}

// newConfirmation draws a link: its token in clear, for the e-mail, and what
// the database keeps.
func (s *Service) newConfirmation() (string, Confirmation, error) {
	token, hash, err := newToken()
	if err != nil {
		return "", Confirmation{}, err
	}
	return token, Confirmation{TokenHash: hash, ExpiresAt: s.now().Add(ConfirmationLifetime)}, nil
}
