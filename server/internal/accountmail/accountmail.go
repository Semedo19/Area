// Package accountmail writes the e-mails of the accounts: the confirmation
// link of a new one (ADR 0030), in the language of the user.
package accountmail

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"area/server/internal/auth"
	"area/server/internal/mail"
)

// confirmPath is the page of the web client that reads the token of the link
// and confirms the account (contract, POST /auth/register). The token goes in
// the fragment, which browsers never send to a server.
const confirmPath = "/confirm#token="

// errNoWebOrigin: a link needs the address of the web client.
var errNoWebOrigin = errors.New("WEB_ORIGIN is unset: no confirmation link can be written")

// Sender delivers a message: *mail.Client.
type Sender interface {
	Send(ctx context.Context, message mail.Message) error
}

// Mailer writes the e-mails and hands them to a Sender.
type Mailer struct {
	sender    Sender
	webOrigin string
}

var _ auth.Mailer = (*Mailer)(nil)

// New returns a Mailer whose links open the web client at webOrigin, such as
// https://area.example.com.
func New(sender Sender, webOrigin string) *Mailer {
	return &Mailer{sender: sender, webOrigin: webOrigin}
}

// SendConfirmation sends the confirmation link of an account.
func (m *Mailer) SendConfirmation(ctx context.Context, confirmation auth.ConfirmationMail) error {
	if m.webOrigin == "" {
		return errNoWebOrigin
	}
	text, ok := confirmationTexts[confirmation.Language]
	if !ok {
		text = confirmationTexts[auth.French]
	}
	link := m.webOrigin + confirmPath + confirmation.Token
	return m.sender.Send(ctx, mail.Message{
		To:      confirmation.To,
		Subject: text.subject,
		Body:    strings.Join([]string{text.before, link, fmt.Sprintf(text.after, int(auth.ConfirmationLifetime.Hours()))}, "\n\n") + "\n",
	})
}

// text is an e-mail around its link.
type text struct {
	subject, before string
	// after takes the lifetime of the link, in hours.
	after string
}

// confirmationTexts never quote what the user typed: anyone can send this
// e-mail to any address, and must not choose its content.
var confirmationTexts = map[auth.Language]text{
	auth.French: {
		subject: "Confirmez votre compte AREA",
		before: "Bonjour,\n\n" +
			"Un compte AREA vient d'être créé avec cette adresse. Pour le confirmer, ouvrez ce lien et " +
			"saisissez le mot de passe choisi à l'inscription :",
		after: "Ce lien ne sert qu'une fois et vaut %d heures. Passé ce délai, connectez-vous pour en demander un nouveau.\n\n" +
			"Si vous n'avez pas créé ce compte, n'ouvrez pas le lien et ignorez ce message : sans confirmation, " +
			"personne ne peut s'y connecter.",
	},
	auth.English: {
		subject: "Confirm your AREA account",
		before: "Hello,\n\n" +
			"An AREA account has just been created with this address. To confirm it, open this link " +
			"and enter the password you chose when signing up:",
		after: "This link works once, for %d hours. After that, log in to ask for a new one.\n\n" +
			"If you did not create this account, do not open the link and ignore this message: without confirmation, " +
			"nobody can log in to it.",
	},
}
