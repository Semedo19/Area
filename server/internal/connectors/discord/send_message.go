package discord

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf16"

	"area/server/internal/node"
)

// maxContent is the longest message Discord accepts, in characters.
const maxContent = 2000

// ellipsis marks a text cut at maxContent.
const ellipsis = "…"

// mentions lets no one named in a message be notified: no member, no role,
// never @everyone nor @here. The text often comes from another service, such
// as the body of an issue in a public repository, where anyone can write a
// mention: it must not ping the members of the server. The mentions still
// show in the message. It is not nil: Discord reads null as its default,
// which notifies everyone named.
var mentions = []string{}

// sendForbidden is the failure of a bot that may not write in the channel.
// Discord also answers 403 for a channel of a server where the bot was never
// added: the message names that case too.
const sendForbidden = "the bot may not see this channel or send messages in it, or the channel is in a server where the bot was not added"

// sendMessage posts a message in a channel of the server that the user
// linked, with the bot's token (ADR 0019).
type sendMessage struct {
	apiURL string
}

func (sendMessage) Spec() node.Spec {
	return node.Spec{
		ID:          "discord.send_message",
		Name:        node.Text{"en": "Send a message", "fr": "Envoyer un message"},
		Description: node.Text{"en": "The bot posts a message in a channel of your server", "fr": "Le bot publie un message dans un salon de votre serveur"},
		Params: []node.Param{
			channelParam(),
			{
				ID: "text", Type: node.TypeString, Required: true,
				Name: node.Text{"en": "Message", "fr": "Message"},
				Description: node.Text{
					"en": "Up to 2000 characters: a longer text is cut. Mentions, @everyone and @here included, notify no one.",
					"fr": "Jusqu'à 2000 caractères : un texte plus long est coupé. Les mentions, @everyone et @here compris, ne notifient personne.",
				},
			},
		},
		Outputs: []node.Output{
			{ID: "message_url", Type: node.TypeString, Name: node.Text{"en": "Message link", "fr": "Lien du message"}},
		},
	}
}

func (sendMessage) Validate(params node.Values) []node.ParamError {
	errs := checkChannelParam(params)
	// At run time, a text whose key paths were all missing can be empty
	// (ADR 0009): Discord refuses an empty message.
	if text, ok := params["text"].(string); ok && strings.TrimSpace(text) == "" {
		errs = append(errs, node.ParamError{Param: "text", Reason: "must not be empty"})
	}
	return errs
}

// Execute checks that the channel belongs to the linked server, then posts
// the message.
func (s sendMessage) Execute(ctx context.Context, in node.ExecInput) (node.Values, error) {
	guild := in.Account
	channelID, _ := in.Params["channel"].(string)
	text, _ := in.Params["text"].(string)
	if failure := checkChannel(ctx, in.HTTP, s.apiURL, guild, channelID, sendForbidden); failure != nil {
		return nil, failure
	}

	body := outgoingMessage{Content: truncate(text), AllowedMentions: allowedMentions{Parse: mentions}}
	var sent message
	status, failure := call(ctx, in.HTTP, http.MethodPost, s.apiURL+"/channels/"+channelID+"/messages", body, &sent)
	switch {
	case status == http.StatusForbidden:
		return nil, refused(ctx, in.HTTP, s.apiURL, guild, sendForbidden)
	case failure != nil:
		return nil, failure
	case !IsID(sent.ID):
		return nil, node.Permanent(node.CodeInvalidResponse, "the sent message has no valid id")
	}
	return node.Values{"message_url": messageURL(guild, channelID, sent.ID)}, nil
}

// truncate cuts a text longer than maxContent, and marks the cut with an
// ellipsis: a long issue body must not stop the message. Characters are
// counted in UTF-16 units, as a browser counts them: an emoji counts twice,
// which keeps the text within the limit however Discord counts.
func truncate(text string) string {
	// cut is where the text stops to leave room for the ellipsis, one unit.
	units, cut := 0, -1
	for i, r := range text {
		units += utf16.RuneLen(r)
		if cut < 0 && units > maxContent-1 {
			cut = i
		}
		if units > maxContent {
			return text[:cut] + ellipsis
		}
	}
	return text
}

// message is the part of a created message the node reads.
type message struct {
	ID string `json:"id"`
}

// outgoingMessage is the body of POST /channels/{id}/messages.
type outgoingMessage struct {
	Content         string          `json:"content"`
	AllowedMentions allowedMentions `json:"allowed_mentions"`
}

type allowedMentions struct {
	Parse []string `json:"parse"`
}
