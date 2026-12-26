package discord

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"area/server/internal/node"
)

// discordEpoch is the start of the Discord ids, in Unix milliseconds: the 42
// high bits of an id count the milliseconds since then, so ids grow with
// time, and an id can be built from a date.
const discordEpoch = 1420070400000

// messagesPerPage and maxMessagePages bound one poll to 500 messages, the
// most Discord gives in one page times five. A poll usually finds a few
// messages, and the scheduler polls again at its next cycle. Past the bound,
// the messages posted latest are lost without a trace, and the scheduler
// moves the cursor on, as for github.issue_opened (#49): it matters only when
// the cursor stood still, while the Subscription waits for a reconnection or
// the scheduler was stopped (ADR 0010).
const (
	messagesPerPage = 100
	maxMessagePages = 5
)

// postedTypes are the types of message a member writes: 0, a plain message,
// and 19, a reply. The others are written by Discord itself, such as a
// member who joins, a pinned message or a new thread.
var postedTypes = map[int]bool{0: true, 19: true}

// readForbidden is the failure of a bot that may not read the channel: it does
// not see it, or lacks the right to connect to a voice channel. Discord also
// answers 403 for a channel of a server where the bot was never added: the
// message names that case too. A bot that may not read the message history
// gets no 403, but an empty list: Poll cannot tell it from a quiet channel.
const readForbidden = "the bot may not see this channel, or connect to it if it is a voice channel, or the channel is in a server where the bot was not added"

// messagePosted detects the messages posted by members in a channel of the
// server that the user linked, by polling the list of its messages with the
// bot's token (ADR 0010, ADR 0019). The occurrence id is the id of the
// message, stable and never reused: a message read again by the next poll,
// within the margin of the scheduler, starts no second run.
//
// The messages of bots and webhooks are left out, ours included: a workflow
// that answers in the channel it watches would otherwise start itself again
// with each of its own messages, without end.
type messagePosted struct {
	apiURL string
}

func (messagePosted) Spec() node.Spec {
	return node.Spec{
		ID:          "discord.message_posted",
		Name:        node.Text{"en": "New message", "fr": "Nouveau message"},
		Description: node.Text{"en": "A member posts a message in a channel of your server", "fr": "Un membre publie un message dans un salon de votre serveur"},
		Params:      []node.Param{channelParam()},
		Outputs: []node.Output{
			// Empty for a message without text: a file alone, a voice message or
			// a forwarded one. An empty text is a value, not a missing one
			// (ADR 0009): the key is not optional.
			{ID: "content", Type: node.TypeString, Name: node.Text{"en": "Message", "fr": "Message"}},
			{ID: "author", Type: node.TypeString, Name: node.Text{"en": "Author", "fr": "Auteur"}},
			{ID: "message_url", Type: node.TypeString, Name: node.Text{"en": "Message link", "fr": "Lien du message"}},
		},
	}
}

func (messagePosted) Validate(params node.Values) []node.ParamError {
	return checkChannelParam(params)
}

// Poll checks that the channel belongs to the linked server, then reads the
// messages posted at or after in.Since, oldest page first. Discord filters
// the list by id only: the id of in.Since, built from the date, stands for
// the cursor. Within a page, Discord gives the newest message first. It does
// not document which messages a full page holds: Poll assumes those right
// after the id, and goes on from the newest one it read.
func (a messagePosted) Poll(ctx context.Context, in node.PollInput) ([]node.Occurrence, error) {
	guild := in.Account
	channelID, _ := in.Params["channel"].(string)
	if failure := checkChannel(ctx, in.HTTP, a.apiURL, guild, channelID, readForbidden); failure != nil {
		return nil, failure
	}

	after := idBefore(in.Since)
	found := []node.Occurrence{}
	for pages := 0; pages < maxMessagePages; pages++ {
		query := url.Values{"after": {after}, "limit": {strconv.Itoa(messagesPerPage)}}
		var page []postedMessage
		status, failure := call(ctx, in.HTTP, http.MethodGet,
			a.apiURL+"/channels/"+channelID+"/messages?"+query.Encode(), nil, &page)
		switch {
		case status == http.StatusForbidden:
			return nil, refused(ctx, in.HTTP, a.apiURL, guild, readForbidden)
		case failure != nil:
			return nil, failure
		}
		newest := after
		for _, m := range page {
			if IsID(m.ID) && later(m.ID, newest) {
				newest = m.ID
			}
			if m.byMember() && !m.Timestamp.Before(in.Since) {
				found = append(found, m.occurrence(guild, channelID))
			}
		}
		// A short page is the last one. An id that did not move would ask
		// for the same page again.
		if len(page) < messagesPerPage || newest == after {
			break
		}
		after = newest
	}
	return found, nil
}

// idBefore returns the id just before the first one Discord could give at t:
// the list returns the messages whose id is strictly greater.
func idBefore(t time.Time) string {
	ms := t.UnixMilli() - discordEpoch
	if ms <= 0 {
		return "0"
	}
	return strconv.FormatUint(uint64(ms)<<22-1, 10)
}

// later reports whether the id a is greater than the id b. Both are written
// in decimal without leading zeros, so the longer one is greater, and two of
// the same length compare as text.
func later(a, b string) bool {
	if len(a) != len(b) {
		return len(a) > len(b)
	}
	return a > b
}

// postedMessage holds the fields read from an item of the message list.
type postedMessage struct {
	ID        string    `json:"id"`
	Type      int       `json:"type"`
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
	// WebhookID is set on a message posted through a webhook.
	WebhookID string `json:"webhook_id"`
	Author    struct {
		Username string `json:"username"`
		Bot      bool   `json:"bot"`
	} `json:"author"`
}

// byMember tells a message that a member wrote from one written by a bot, a
// webhook or Discord itself.
func (m postedMessage) byMember() bool {
	return postedTypes[m.Type] && !m.Author.Bot && m.WebhookID == ""
}

// occurrence publishes the keys of the declaration. An invalid id leaves the
// occurrence id empty, which the registry rejects. The content is empty for
// every message if the application lost the Message Content intent
// (ADR 0019).
func (m postedMessage) occurrence(guild, channelID string) node.Occurrence {
	id := ""
	if IsID(m.ID) {
		id = m.ID
	}
	return node.Occurrence{ID: id, At: m.Timestamp, Outputs: node.Values{
		"content":     m.Content,
		"author":      m.Author.Username,
		"message_url": messageURL(guild, channelID, m.ID),
	}}
}
