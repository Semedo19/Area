// Package gmail holds the Gmail service and its node types (#86, #87). Users
// link it through the Google client of the application, with a Subscription of its
// own, apart from the one of Google Calendar (ADR 0008). The access token
// lasts 1 h, and the connectors renew it.
package gmail

import (
	"net/http"
	"strings"

	"area/server/internal/node"
	"area/server/internal/outbound"
	"area/server/internal/secret"
)

// APIURL is the address of the Gmail API. Tests give a fake one to
// NewService.
const APIURL = "https://gmail.googleapis.com/gmail/v1"

// The client, for the link flow of the Subscriptions (ADR 0016). Its id and
// secret come from the environment (config.Google).
const (
	// AuthorizeURL is the consent page of Google. access_type=offline asks
	// for a refresh token, without which the hooks would stop after 1 h.
	// Google gives one at the first consent only: prompt=consent asks again
	// at each link, so that linking Gmail again gives a new one.
	AuthorizeURL = "https://accounts.google.com/o/oauth2/v2/auth?access_type=offline&prompt=consent"
	TokenURL     = "https://oauth2.googleapis.com/token" //nolint:gosec // a public endpoint, not a credential
)

// reactionHeader marks the mails that gmail.send_email sends, with the id of
// the node type. gmail.email_received leaves them out, whoever received them:
// two accounts whose workflows answer each other would otherwise never stop.
const reactionHeader = "X-AREA-Reaction"

// Scopes are what the client asks for, and nothing more: reading the mails,
// for gmail.email_received, and sending one, for gmail.send_email. The
// narrower gmail.metadata does not allow a search, which the filter of the
// Action needs; gmail.send does not allow to read anything.
func Scopes() []string {
	return []string{
		"https://www.googleapis.com/auth/gmail.readonly",
		"https://www.googleapis.com/auth/gmail.send",
	}
}

// UserClient returns a copy of client that sends the delegated token of a
// user with every request to apiURL, and to no other scheme or host
// (outbound.HostClient). The connectors service gives this client to the
// Gmail nodes, which never read the token (ADR 0008). apiURL is an absolute
// URL, such as APIURL.
func UserClient(client *http.Client, apiURL string, token secret.Value) *http.Client {
	return outbound.HostClient(client, apiURL, func(h http.Header) {
		h.Set("Authorization", "Bearer "+token.Reveal())
	})
}

// NewService declares Gmail and its node types, calling the API at apiURL.
func NewService(apiURL string) node.Service {
	apiURL = strings.TrimSuffix(apiURL, "/")
	return node.Service{
		Spec: node.ServiceSpec{
			ID:           "gmail",
			Name:         node.Text{"en": "Gmail", "fr": "Gmail"},
			Description:  node.Text{"en": "The mails of your Gmail account", "fr": "Les mails de votre compte Gmail"},
			Subscription: node.SubscriptionOAuth2,
		},
		Actions:   []node.Action{emailReceived{apiURL: apiURL}},
		Reactions: []node.Reaction{sendEmail{apiURL: apiURL}},
	}
}
