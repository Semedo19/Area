package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf16"

	"area/server/internal/node"
	"area/server/internal/outbound"
)

// maxContent is the longest message Discord accepts, in characters.
const maxContent = 2000

// ellipsis marks a text cut at maxContent.
const ellipsis = "…"

// snowflake is the id of a Discord channel, server or message: a 64-bit
// integer written in decimal, 17 to 20 digits since 2015.
var snowflake = regexp.MustCompile(`^[1-9][0-9]{16,19}$`)

// mentions lets no one named in a message be notified: no member, no role,
// never @everyone nor @here. The text often comes from another service, such
// as the body of an issue in a public repository, where anyone can write a
// mention: it must not ping the members of the server. The mentions still
// show in the message. It is not nil: Discord reads null as its default,
// which notifies everyone named.
var mentions = []string{}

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
			{
				ID: "channel", Type: node.TypeString, Required: true,
				Name: node.Text{"en": "Channel id", "fr": "Identifiant du salon"},
				Description: node.Text{
					"en": "17 to 20 digits. In Discord, turn on Developer Mode, then right-click the channel and choose Copy Channel ID. The channel must be in the server where you added the bot.",
					"fr": "17 à 20 chiffres. Dans Discord, activez le mode développeur, puis faites un clic droit sur le salon et choisissez « Copier l'identifiant du salon ». Le salon doit être dans le serveur où vous avez ajouté le bot.",
				},
			},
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
	var errs []node.ParamError
	if channel, ok := params["channel"].(string); ok && !snowflake.MatchString(channel) {
		errs = append(errs, node.ParamError{Param: "channel", Reason: "must be the id of a channel: 17 to 20 digits"})
	}
	// At run time, a text whose key paths were all missing can be empty
	// (ADR 0009): Discord refuses an empty message.
	if text, ok := params["text"].(string); ok && strings.TrimSpace(text) == "" {
		errs = append(errs, node.ParamError{Param: "text", Reason: "must not be empty"})
	}
	return errs
}

// Execute checks that the channel belongs to the linked server, then posts
// the message. Without that check, any user could make the bot speak in the
// server of another (ADR 0019).
func (s sendMessage) Execute(ctx context.Context, in node.ExecInput) (node.Values, error) {
	guild := in.Account
	if !snowflake.MatchString(guild) {
		return nil, node.Permanent(node.CodeForbidden, "no Discord server is linked to this account")
	}
	channelID, _ := in.Params["channel"].(string)
	text, _ := in.Params["text"].(string)

	var ch channel
	status, failure := s.call(ctx, in.HTTP, http.MethodGet, "/channels/"+channelID, nil, &ch)
	switch {
	case status == http.StatusNotFound:
		return nil, node.Permanent(node.CodeInvalidParams, "channel not found")
	case status == http.StatusForbidden:
		return nil, s.refused(ctx, in.HTTP, guild)
	case failure != nil:
		return nil, failure
	case ch.GuildID != guild:
		// A channel of another server, or a direct message, which has none.
		return nil, node.Permanent(node.CodeInvalidParams, "the channel is not in the Discord server linked to this account")
	}

	body := outgoingMessage{Content: truncate(text), AllowedMentions: allowedMentions{Parse: mentions}}
	var sent message
	status, failure = s.call(ctx, in.HTTP, http.MethodPost, "/channels/"+channelID+"/messages", body, &sent)
	switch {
	case status == http.StatusForbidden:
		return nil, s.refused(ctx, in.HTTP, guild)
	case failure != nil:
		return nil, failure
	case !snowflake.MatchString(sent.ID):
		return nil, node.Permanent(node.CodeInvalidResponse, "the sent message has no valid id")
	}
	return node.Values{"message_url": webURL + "/channels/" + guild + "/" + channelID + "/" + sent.ID}, nil
}

// refused tells a bot removed from the linked server from a bot that lacks a
// permission on the channel: Discord answers 403 to both (ADR 0019). Only the
// first needs the user to link Discord again.
func (s sendMessage) refused(ctx context.Context, client *http.Client, guild string) *node.Error {
	status, failure := s.call(ctx, client, http.MethodGet, "/guilds/"+guild, nil, nil)
	switch {
	case status == http.StatusForbidden || status == http.StatusNotFound:
		return node.Permanent(node.CodeTokenRejected, "the bot is no longer in the linked Discord server: link Discord again")
	case failure != nil:
		return failure
	default:
		// Discord also answers 403 for a channel of a server where the bot
		// was never added: the message names that case too.
		return node.Permanent(node.CodeForbidden,
			"the bot may not see this channel or send messages in it, or the channel is in a server where the bot was not added")
	}
}

// call sends one request to the API and decodes its JSON answer into out,
// unless out is nil. It returns the status of the answer, 0 without one, and
// the failure of the call, if any.
func (s sendMessage) call(ctx context.Context, client *http.Client, method, path string, body, out any) (int, *node.Error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, node.Permanent(node.CodeInvalidParams, "cannot encode the message")
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.apiURL+path, reader)
	if err != nil {
		return 0, node.Permanent(node.CodeInvalidParams, "cannot build the request to Discord")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if failure := outbound.Classify(resp, err); failure != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
			_ = resp.Body.Close()
		}
		return status, discordFailure(failure)
	}
	defer func() { _ = resp.Body.Close() }()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return resp.StatusCode, decodeFailure(err)
		}
	}
	return resp.StatusCode, nil
}

// discordFailure adjusts the classification of outbound.Classify to
// Discord. A 401 refuses the bot's token, which the application holds, not
// the user: linking Discord again would not help, so it is no
// token_rejected, which would pause the user's workflows.
func discordFailure(failure *node.Error) *node.Error {
	if failure.Code == node.CodeTokenRejected {
		return node.Permanent(node.CodeForbidden, "Discord refused the bot token")
	}
	return failure
}

// decodeFailure tells a body that is not the expected JSON object, a
// permanent failure, from a body cut by the network or by the size limit.
// An empty body ends at io.EOF before any value; a cut one, at
// io.ErrUnexpectedEOF.
func decodeFailure(err error) *node.Error {
	var syntax *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &typeErr) || errors.Is(err, io.EOF) {
		return node.Permanent(node.CodeInvalidResponse, "Discord did not answer the expected JSON object")
	}
	return outbound.Classify(nil, err)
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

// channel is the part of GET /channels/{id} the node reads.
type channel struct {
	GuildID string `json:"guild_id"`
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
