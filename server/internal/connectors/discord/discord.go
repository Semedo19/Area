// Package discord holds the Discord service and its node types. Users link
// it by adding the bot shared by the application to their server
// (ADR 0019): the nodes call Discord with the bot's token, and act only in
// the server that the user's Subscription links (node.ExecInput.Account).
package discord

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"area/server/internal/node"
	"area/server/internal/secret"
)

// APIURL is the address of the Discord HTTP API, at a pinned version: a new
// version cannot change the fields the node types read. Tests give a fake
// one to NewService and BotClient.
const APIURL = "https://discord.com/api/v10"

// The application, for the link flow of the Subscriptions (ADR 0016,
// ADR 0019). Its client id and secret come from the environment
// (config.Discord). The scope bot adds the bot to a server that the user
// manages, which Discord names in the answer of the exchange.
const (
	// AuthorizeURL is the consent page of Discord, for an install on a
	// server (integration_type 0), not on a user, with the permissions the
	// bot asks for there (ADR 0019): 68608 is View Channels (1 << 10), Send
	// Messages (1 << 11), and Read Message History (1 << 16) for the Action
	// of #85. They are all asked for now: one added later would make every
	// user add the bot again. A test checks the sum.
	AuthorizeURL = "https://discord.com/oauth2/authorize?integration_type=0&permissions=68608"
	TokenURL     = "https://discord.com/api/oauth2/token" //nolint:gosec // a public endpoint, not a credential
	Scope        = "bot"
)

// snowflake is the form of a Discord id.
var snowflake = regexp.MustCompile(`^[1-9][0-9]{16,19}$`)

// IsID reports whether id is a Discord id, of a channel, a server or a
// message: a 64-bit integer written in decimal, 17 to 20 digits since 2015.
// The connectors check with it the server of a link, the nodes the ids they
// are given and read.
func IsID(id string) bool {
	return snowflake.MatchString(id)
}

// webURL is the address of the links to messages that the nodes publish.
const webURL = "https://discord.com"

// userAgent names the bot as Discord asks every bot to: "DiscordBot ($url,
// $versionNumber)".
const userAgent = "DiscordBot (https://github.com/Semedo19/Area, 0.1)"

// NewService declares Discord and its node types, calling the API at apiURL.
func NewService(apiURL string) node.Service {
	apiURL = strings.TrimSuffix(apiURL, "/")
	return node.Service{
		Spec: node.ServiceSpec{
			ID:          "discord",
			Name:        node.Text{"en": "Discord", "fr": "Discord"},
			Description: node.Text{"en": "Messages in the server where you add the bot", "fr": "Messages dans le serveur où vous ajoutez le bot"},
			// The user adds the bot to a server through OAuth2: Discord lets
			// only a member who can manage that server do it (ADR 0019).
			Subscription: node.SubscriptionOAuth2,
		},
		Reactions: []node.Reaction{sendMessage{apiURL: apiURL}},
	}
}

// BotClient returns a copy of client that sends the bot's token, and the
// user agent Discord asks for, with every request to apiURL, and to no other
// scheme or host: the token never leaves for another service. The connectors
// service gives this client to the Discord nodes, which never read the token
// (ADR 0008). apiURL is an absolute URL, such as APIURL.
func BotClient(client *http.Client, apiURL string, token secret.Value) *http.Client {
	api, err := url.Parse(apiURL)
	if err != nil {
		// A host never matches: the token is sent nowhere.
		api = &url.URL{}
	}
	next := client.Transport
	if next == nil {
		next = http.DefaultTransport //nolint:forbidigo // only when the caller's client has none; its timeouts stay
	}
	bot := *client
	bot.Transport = botTransport{next: next, scheme: api.Scheme, host: api.Host, Token: token}
	return &bot
}

// botTransport adds the bot's token to the requests to the Discord API.
type botTransport struct {
	next         http.RoundTripper
	scheme, host string
	// Token is exported so that fmt prints it through secret.Value, hidden:
	// it cannot call the methods of an unexported field.
	Token secret.Value
}

func (b botTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme == b.scheme && req.URL.Host == b.host {
		// A RoundTripper must not change the request it was given.
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bot "+b.Token.Reveal())
		req.Header.Set("User-Agent", userAgent)
	}
	return b.next.RoundTrip(req)
}

// CloseIdleConnections lets Client.CloseIdleConnections reach the pool, at
// shutdown.
func (b botTransport) CloseIdleConnections() {
	type idleCloser interface{ CloseIdleConnections() }
	if c, ok := b.next.(idleCloser); ok {
		c.CloseIdleConnections()
	}
}
