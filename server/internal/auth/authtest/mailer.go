package authtest

import (
	"context"
	"slices"
	"sync"
	"testing"

	"area/server/internal/auth"
)

// Mailer keeps the confirmation e-mails instead of sending them. It is safe
// for concurrent use; its zero value is ready.
type Mailer struct {
	mu    sync.Mutex
	mails []auth.ConfirmationMail
}

var _ auth.Mailer = (*Mailer)(nil)

func (m *Mailer) SendConfirmation(_ context.Context, mail auth.ConfirmationMail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mails = append(m.mails, mail)
	return nil
}

// Count returns the number of e-mails sent.
func (m *Mailer) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.mails)
}

// LastTo returns the last e-mail sent to address, or fails the test when there
// is none.
func (m *Mailer) LastTo(t testing.TB, address string) auth.ConfirmationMail {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, mail := range slices.Backward(m.mails) {
		if mail.To == address {
			return mail
		}
	}
	t.Fatalf("no confirmation e-mail was sent to %s", address)
	return auth.ConfirmationMail{}
}

// Inline is an auth.Background that runs each task at once, before Add
// returns, so that a test sees its effects. It drops the errors.
type Inline struct{}

var _ auth.Background = Inline{}

func (Inline) Add(_ string, task func(context.Context) error) { _ = task(context.Background()) }
