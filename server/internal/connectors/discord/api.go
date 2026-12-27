package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"area/server/internal/node"
	"area/server/internal/outbound"
)

// channelParam is the channel a node acts in, the same for every node type.
func channelParam() node.Param {
	return node.Param{
		ID: "channel", Type: node.TypeString, Required: true,
		Name: node.Text{"en": "Channel id", "fr": "Identifiant du salon"},
		Description: node.Text{
			"en": "17 to 20 digits. In Discord, turn on Developer Mode, then right-click the channel and choose Copy Channel ID. The channel must be in the server where you added the bot.",
			"fr": "17 à 20 chiffres. Dans Discord, activez le mode développeur, puis faites un clic droit sur le salon et choisissez « Copier l'identifiant du salon ». Le salon doit être dans le serveur où vous avez ajouté le bot.",
		},
	}
}

// checkChannelParam is the rule of Validate on channelParam.
func checkChannelParam(params node.Values) []node.ParamError {
	if channel, ok := params["channel"].(string); ok && !IsID(channel) {
		return []node.ParamError{{Param: "channel", Reason: "must be the id of a channel: 17 to 20 digits"}}
	}
	return nil
}

// checkChannel makes sure that a channel belongs to the server linked by the
// user's Subscription, before a node reads or writes in it. Without that
// check, any user could make the bot speak, or read, in the server of
// another (ADR 0019). forbidden is the message of a refusal on the channel.
func checkChannel(ctx context.Context, client *http.Client, apiURL, guild, channelID, forbidden string) *node.Error {
	if !IsID(guild) {
		return node.Permanent(node.CodeForbidden, "no Discord server is linked to this account")
	}
	var ch channel
	status, failure := call(ctx, client, http.MethodGet, apiURL+"/channels/"+channelID, nil, &ch)
	switch {
	case status == http.StatusNotFound:
		return node.Permanent(node.CodeInvalidParams, "channel not found")
	case status == http.StatusForbidden:
		return refused(ctx, client, apiURL, guild, forbidden)
	case failure != nil:
		return failure
	case ch.GuildID != guild:
		// A channel of another server, or a direct message, which has none.
		return node.Permanent(node.CodeInvalidParams, "the channel is not in the Discord server linked to this account")
	}
	return nil
}

// refused tells a bot removed from the linked server from a bot that lacks a
// permission on the channel: Discord answers 403 to both (ADR 0019). Only the
// first needs the user to link Discord again. forbidden is the message of the
// second.
func refused(ctx context.Context, client *http.Client, apiURL, guild, forbidden string) *node.Error {
	status, failure := call(ctx, client, http.MethodGet, apiURL+"/guilds/"+guild, nil, nil)
	switch {
	case status == http.StatusForbidden || status == http.StatusNotFound:
		return node.Permanent(node.CodeTokenRejected, "the bot is no longer in the linked Discord server: link Discord again")
	case failure != nil:
		return failure
	default:
		return node.Permanent(node.CodeForbidden, forbidden)
	}
}

// call sends one request to the API and decodes its JSON answer into out,
// unless out is nil. It returns the status of the answer, 0 without one, and
// the failure of the call, if any.
func call(ctx context.Context, client *http.Client, method, address string, body, out any) (int, *node.Error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, node.Permanent(node.CodeInvalidParams, "cannot encode the message")
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, reader)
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
			return resp.StatusCode, outbound.DecodeFailure(err, "Discord did not answer the expected JSON")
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

// channel is the part of GET /channels/{id} the nodes read.
type channel struct {
	GuildID string `json:"guild_id"`
}
