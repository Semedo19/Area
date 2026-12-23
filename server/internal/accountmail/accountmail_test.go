package accountmail_test

import (
	"context"
	"strings"
	"testing"

	"area/server/internal/accountmail"
	"area/server/internal/auth"
	"area/server/internal/mail"
)

type outbox struct{ sent []mail.Message }

func (o *outbox) Send(_ context.Context, message mail.Message) error {
	o.sent = append(o.sent, message)
	return nil
}

func TestTheConfirmationIsWrittenInTheLanguageOfTheUser(t *testing.T) {
	for _, tc := range []struct {
		language       auth.Language
		subject, words string
	}{
		{auth.French, "Confirmez votre compte AREA", "vaut 24 heures"},
		{auth.English, "Confirm your AREA account", "for 24 hours"},
		{"de", "Confirmez votre compte AREA", "vaut 24 heures"},
	} {
		t.Run(string(tc.language), func(t *testing.T) {
			box := &outbox{}

			err := accountmail.New(box, "https://area.example.com").SendConfirmation(t.Context(),
				auth.ConfirmationMail{To: "alice@example.com", Token: "a-token", Language: tc.language})

			if err != nil || len(box.sent) != 1 {
				t.Fatalf("SendConfirmation: %v, %d messages, want one", err, len(box.sent))
			}
			got := box.sent[0]
			if got.To != "alice@example.com" || got.Subject != tc.subject || !strings.Contains(got.Body, tc.words) {
				t.Errorf("message = %+v, want %q and %q", got, tc.subject, tc.words)
			}
			// On a line of its own: every mail client then makes it a link.
			if !strings.Contains(got.Body, "\nhttps://area.example.com/confirm#token=a-token\n") {
				t.Errorf("body = %q, want the link on its line", got.Body)
			}
		})
	}
}

func TestNoLinkWithoutTheAddressOfTheWebClient(t *testing.T) {
	box := &outbox{}

	err := accountmail.New(box, "").SendConfirmation(t.Context(), auth.ConfirmationMail{To: "alice@example.com", Token: "a-token"})

	if err == nil || !strings.Contains(err.Error(), "WEB_ORIGIN") || len(box.sent) != 0 {
		t.Fatalf("got %v and %d messages, want an error that names WEB_ORIGIN", err, len(box.sent))
	}
}
