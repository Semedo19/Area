package auth

import (
	"context"
	"errors"
)

// The link of an external identity to an existing account (ADR 0034).

// HasIdentity reports whether account has an identity of issuer.
func (s *Service) HasIdentity(ctx context.Context, account Account, issuer string) (bool, error) {
	linked, err := s.store.HasIdentity(ctx, account.ID, issuer)
	return linked, wrap("read the identity of an account", err)
}

// CheckIdentityLink reports whether account may link an identity of issuer,
// which will log into it for good: a session is not enough, its password is
// asked again. It returns ErrAccountLinked when the account already has one,
// before looking at the password, which an account created by an identity does
// not have, or ErrInvalidCredentials.
func (s *Service) CheckIdentityLink(ctx context.Context, account Account, issuer, password string) error {
	linked, err := s.HasIdentity(ctx, account, issuer)
	if err != nil {
		return err
	}
	if linked {
		return ErrAccountLinked
	}
	// As for Login, a password that registration would refuse is not hashed.
	if _, ok := passwordLengthRule(password); !ok {
		return ErrInvalidCredentials
	}
	credentials, err := s.credentials(ctx, account.Email)
	if err != nil {
		return err
	}
	match, err := s.verify(ctx, credentials.PasswordHash, password)
	if err != nil {
		return err
	}
	if !match {
		return ErrInvalidCredentials
	}
	return nil
}

// LinkIdentity links identity to account, whatever its address. It returns
// ErrAccountLinked when the account already has an identity of this issuer,
// this one included, or ErrIdentityTaken when identity logs into another
// account.
func (s *Service) LinkIdentity(ctx context.Context, account Account, identity Identity) error {
	err := s.store.LinkIdentity(ctx, account.ID, identity)
	if !errors.Is(err, ErrIdentityTaken) {
		return wrap("link an identity", err)
	}
	owner, err := s.store.AccountByIdentity(ctx, identity.Issuer, identity.Subject)
	if err != nil {
		return wrap("read the account of an identity", err)
	}
	if owner.ID == account.ID {
		return ErrAccountLinked
	}
	return ErrIdentityTaken
}
