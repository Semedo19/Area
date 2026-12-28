package gmail

import (
	"bytes"
	"context"
	"encoding/base64"
	"mime"
	"mime/quotedprintable"
	netmail "net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"area/server/internal/node"
)

// maxSubjectRunes bounds the subject, which often comes from another service:
// a longer one is cut rather than refused.
const maxSubjectRunes = 250

// sendEmail sends a mail from the account of the user. Its parameters usually
// come from the nodes before it: {{ trigger.from }}, and a subject and a text
// with key paths (ADR 0009).
//
// A retry may send the mail twice, when Gmail sent it but the run saw a
// temporary failure: a timeout that lost the answer, or a 5xx sent after the
// mail left. ADR 0013 accepts that limit.
type sendEmail struct {
	apiURL string
}

func (sendEmail) Spec() node.Spec {
	return node.Spec{
		ID:          "gmail.send_email",
		Name:        node.Text{"en": "Send a mail", "fr": "Envoyer un mail"},
		Description: node.Text{"en": "Sends a mail from your Gmail account", "fr": "Envoie un mail depuis votre compte Gmail"},
		Params: []node.Param{
			{
				ID: "to", Type: node.TypeString, Required: true,
				Name: node.Text{"en": "Recipient", "fr": "Destinataire"},
				Description: node.Text{
					"en": "One address, such as alice@example.com or Alice <alice@example.com>.",
					"fr": "Une seule adresse, par exemple alice@example.com ou Alice <alice@example.com>.",
				},
			},
			{
				ID: "subject", Type: node.TypeString, Required: true,
				Name: node.Text{"en": "Subject", "fr": "Objet"},
				Description: node.Text{
					"en": "On one line, up to 250 characters: a longer subject is cut.",
					"fr": "Sur une ligne, jusqu'à 250 caractères : un objet plus long est coupé.",
				},
			},
			{
				ID: "body", Type: node.TypeString, Required: true,
				Name:        node.Text{"en": "Text", "fr": "Texte"},
				Description: node.Text{"en": "Plain text, without formatting.", "fr": "Texte brut, sans mise en forme."},
			},
		},
		Outputs: []node.Output{
			{ID: "message_id", Type: node.TypeString, Name: node.Text{"en": "Message id", "fr": "Identifiant du message"}},
		},
	}
}

// Validate checks the literal values when a workflow is saved, and the final
// ones before Execute: a subject or a text made only of missing key paths is
// then empty (ADR 0009), and the mail would say nothing.
func (sendEmail) Validate(params node.Values) []node.ParamError {
	var problems []node.ParamError
	if to, ok := params["to"].(string); ok {
		if _, valid := recipient(to); !valid {
			problems = append(problems, node.ParamError{Param: "to", Reason: "must be one mail address"})
		}
	}
	for _, id := range []string{"subject", "body"} {
		if text, ok := params[id].(string); ok && strings.TrimSpace(text) == "" {
			problems = append(problems, node.ParamError{Param: id, Reason: "must not be empty"})
		}
	}
	return problems
}

// Execute sends the mail through users.messages.send, which takes a whole
// RFC 5322 message in base64url.
func (s sendEmail) Execute(ctx context.Context, in node.ExecInput) (node.Values, error) {
	rawTo, _ := in.Params["to"].(string)
	subject, _ := in.Params["subject"].(string)
	body, _ := in.Params["body"].(string)
	to, ok := recipient(rawTo)
	if !ok {
		return nil, node.Permanent(node.CodeInvalidParams, "the recipient is not one mail address")
	}
	content, err := message(to, subject, body)
	if err != nil {
		return nil, node.Permanent(node.CodeInvalidParams, "cannot encode the mail")
	}

	var sent struct {
		ID string `json:"id"`
	}
	payload := map[string]string{"raw": base64.URLEncoding.EncodeToString(content)}
	if failure := post(ctx, in.HTTP, s.apiURL+"/users/me/messages/send", payload, &sent); failure != nil {
		return nil, failure
	}
	if sent.ID == "" {
		return nil, node.Permanent(node.CodeInvalidResponse, "the sent mail has no id")
	}
	return node.Values{"message_id": sent.ID}, nil
}

// recipient returns the bare address of to, and whether to holds exactly one
// address. The name that may come with it is dropped: it is not needed to
// deliver the mail. An address in ASCII without a line break cannot add a
// header.
func recipient(to string) (string, bool) {
	parsed, err := netmail.ParseAddress(to)
	if err != nil {
		parsed, err = netmail.ParseAddress(bracketed(to))
	}
	if err != nil || strings.ContainsFunc(parsed.Address, func(r rune) bool {
		return r > unicode.MaxASCII || unicode.IsControl(r)
	}) {
		return "", false
	}
	return (&netmail.Address{Address: parsed.Address}).String(), true
}

// bracketed returns the <address> that ends to, whatever the name before it,
// or an empty string. Senders write names that RFC 5322 refuses without
// quotes, such as Dupont, Alice <alice@example.com>, and {{ trigger.from }}
// gives them as they are. A second address before it is refused, rather than
// left out without a word, and so is a line break.
func bracketed(to string) string {
	to = strings.TrimSpace(to)
	start := strings.LastIndexByte(to, '<')
	if start < 0 || strings.ContainsAny(to, "\r\n") {
		return ""
	}
	name := to[:start]
	// The last part may hold an @: alice@corp.com <alice@example.com>.
	if last := strings.LastIndexAny(name, ",;>"); last >= 0 && strings.Contains(name[:last], "@") {
		return ""
	}
	return to[start:]
}

// message writes an RFC 5322 message in plain text to to, a value of
// recipient. Gmail adds the sender, which is the account of the user, the
// date and the Message-ID.
func message(to, subject, body string) ([]byte, error) {
	var out bytes.Buffer
	for _, header := range [][2]string{
		{"To", to},
		{"Subject", folded(mime.QEncoding.Encode("utf-8", oneLine(subject)))},
		// No vacation responder should answer it, which could start the
		// workflow again (RFC 3834).
		{"Auto-Submitted", "auto-generated"},
		{reactionHeader, "gmail.send_email"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		out.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	out.WriteString("\r\n")
	text := quotedprintable.NewWriter(&out)
	if _, err := text.Write([]byte(body)); err != nil {
		return nil, err
	}
	if err := text.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// folded puts each encoded word of a header on its own line: a line longer
// than 998 bytes is against RFC 5322, and 250 accented letters take more.
func folded(encoded string) string {
	return strings.ReplaceAll(encoded, "?= =?", "?=\r\n =?")
}

// oneLine puts subject on one line, and cuts it past maxSubjectRunes with an
// ellipsis. The subject often comes from a mail that anyone can send: a line
// break in it must never add a header, such as a hidden recipient.
func oneLine(subject string) string {
	subject = strings.Join(strings.Fields(subject), " ")
	if utf8.RuneCountInString(subject) <= maxSubjectRunes {
		return subject
	}
	return string([]rune(subject)[:maxSubjectRunes-1]) + "…"
}
