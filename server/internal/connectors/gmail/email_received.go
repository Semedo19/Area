package gmail

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"area/server/internal/node"
)

// MaxMails bounds one poll to 50 mails, each one a call: the connectors stop
// a poll after 12 s (config.ReactionTimeout). Past it, the mails left are
// lost without a trace, as for the other Actions: it matters only when the
// cursor stood still for long, or with a filter that matches a flood of mails
// (ADR 0010).
const MaxMails = 50

// leftOut are the labels of the mails that were not received: those the user
// wrote, sent to oneself included, the chats, the spam and the trash. A
// workflow that sends a mail to its own user would otherwise start itself
// again, without end.
var leftOut = []string{"SENT", "DRAFT", "CHAT", "SPAM", "TRASH"}

// emailReceived detects the mails that match a Gmail search, by polling that
// search (ADR 0010). The occurrence id is the id of the message, stable in
// the mailbox: a mail read again by the next poll, within the margin of the
// scheduler, starts no second run.
type emailReceived struct {
	apiURL string
}

func (emailReceived) Spec() node.Spec {
	return node.Spec{
		ID:          "gmail.email_received",
		Name:        node.Text{"en": "Mail received", "fr": "Mail reçu"},
		Description: node.Text{"en": "You receive a mail that matches a filter", "fr": "Vous recevez un mail qui correspond à un filtre"},
		Params: []node.Param{
			{
				ID: "filter", Type: node.TypeString, Required: true,
				Name: node.Text{"en": "Filter", "fr": "Filtre"},
				Description: node.Text{
					"en": "As in the search box of Gmail, such as from:alice@example.com subject:bug. The mails you send, even to yourself, and those sent by AREA never match.",
					"fr": "Comme dans la recherche de Gmail, par exemple from:alice@example.com subject:bug. Les mails que vous envoyez, même à vous-même, et ceux qu'AREA envoie ne correspondent jamais.",
				},
			},
		},
		Outputs: []node.Output{
			// Every mail received has a sender, but not always a subject, nor a
			// text to take the first words of (ADR 0009).
			{ID: "from", Type: node.TypeString, Name: node.Text{"en": "Sender", "fr": "Expéditeur"}},
			{ID: "subject", Type: node.TypeString, Optional: true, Name: node.Text{"en": "Subject", "fr": "Objet"}},
			{ID: "snippet", Type: node.TypeString, Optional: true, Name: node.Text{"en": "First words", "fr": "Premiers mots"}},
			{ID: "date", Type: node.TypeDatetime, Name: node.Text{"en": "Date received", "fr": "Date de réception"}},
			{ID: "message_id", Type: node.TypeString, Name: node.Text{"en": "Message id", "fr": "Identifiant du message"}},
		},
	}
}

func (emailReceived) Validate(params node.Values) []node.ParamError {
	if filter, ok := params["filter"].(string); ok && strings.TrimSpace(filter) == "" {
		return []node.ParamError{{Param: "filter", Reason: "must not be empty"}}
	}
	return nil
}

// Poll searches the mails received since in.Since, then reads each one.
// Gmail documents neither the order of a search nor whether its dates are
// inclusive: Poll asks from one second earlier, and checks the date and the
// labels of each mail itself, which the filter cannot get around.
func (a emailReceived) Poll(ctx context.Context, in node.PollInput) ([]node.Occurrence, error) {
	filter, _ := in.Params["filter"].(string)
	query := url.Values{
		// Our terms come first: a quote left open in the filter would take
		// in what follows it.
		"q":          {"after:" + strconv.FormatInt(in.Since.Unix()-1, 10) + " -in:sent (" + filter + ")"},
		"maxResults": {strconv.Itoa(MaxMails)},
	}
	var list struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if failure := get(ctx, in.HTTP, a.apiURL+"/users/me/messages?"+query.Encode(), &list); failure != nil {
		return nil, failure
	}
	found := []node.Occurrence{}
	for _, item := range list.Messages {
		m, failure := a.read(ctx, in.HTTP, item.ID)
		if failure != nil {
			if failure.Code == node.CodeNotFound {
				continue // deleted since the search
			}
			return nil, failure
		}
		if m.received() && !m.sentByAREA() && (m.InternalDate == 0 || !m.date().Before(in.Since)) {
			found = append(found, m.occurrence())
		}
	}
	return found, nil
}

// read gets the labels, the date and three headers of a mail, never its
// body.
func (a emailReceived) read(ctx context.Context, client *http.Client, id string) (mail, *node.Error) {
	query := url.Values{"format": {"metadata"}, "metadataHeaders": {"From", "Subject", reactionHeader}}
	var m mail
	failure := get(ctx, client, a.apiURL+"/users/me/messages/"+url.PathEscape(id)+"?"+query.Encode(), &m)
	return m, failure
}

// mail holds the fields read from a message.
type mail struct {
	ID       string   `json:"id"`
	LabelIDs []string `json:"labelIds"`
	Snippet  *string  `json:"snippet"`
	// InternalDate is when Google accepted the mail, in Unix milliseconds.
	InternalDate int64 `json:"internalDate,string"`
	Payload      struct {
		Headers []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"headers"`
	} `json:"payload"`
}

func (m mail) received() bool {
	return !slices.ContainsFunc(m.LabelIDs, func(label string) bool { return slices.Contains(leftOut, label) })
}

// sentByAREA tells a mail that a workflow sent, from any account.
func (m mail) sentByAREA() bool {
	_, marked := m.header(reactionHeader)
	return marked
}

// date is when the mail was received. Without one, it is zero: the registry
// then rejects the occurrence, which the scheduler logs.
func (m mail) date() time.Time {
	if m.InternalDate == 0 {
		return time.Time{}
	}
	return time.UnixMilli(m.InternalDate).UTC()
}

// header returns the first header called name, and whether the mail has one.
func (m mail) header(name string) (string, bool) {
	for _, h := range m.Payload.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value, true
		}
	}
	return "", false
}

// occurrence publishes the keys of the declaration, and leaves out those the
// mail does not have (ADR 0009): without a sender, which is not optional, the
// registry rejects the occurrence, which the scheduler logs. Gmail escapes the
// snippet for HTML, which would show &#39; in a Discord message.
func (m mail) occurrence() node.Occurrence {
	outputs := node.Values{"date": m.date(), "message_id": m.ID}
	if from, ok := m.header("From"); ok {
		outputs["from"] = from
	}
	if subject, ok := m.header("Subject"); ok {
		outputs["subject"] = subject
	}
	if m.Snippet != nil {
		outputs["snippet"] = html.UnescapeString(*m.Snippet)
	}
	return node.Occurrence{ID: m.ID, At: m.date(), Outputs: outputs}
}
