// Package github holds the GitHub service and its node types. Users link it
// through an OAuth App that asks for the public_repo scope only (ADR 0019).
// The token reads and writes every public repository of the user, its code
// included, and never a private one; the node types only read and comment
// issues. It does not expire.
package github

import (
	"strings"

	"area/server/internal/node"
)

// APIURL is the address of the GitHub REST API. Tests give a fake one to
// NewService.
const APIURL = "https://api.github.com"

// The OAuth App, for the link flow of the Subscriptions (ADR 0016, #39). Its
// client id and secret come from the environment (config.GitHub).
const (
	AuthorizeURL = "https://github.com/login/oauth/authorize"
	TokenURL     = "https://github.com/login/oauth/access_token" //nolint:gosec // a public endpoint, not a credential
	Scope        = "public_repo"
)

// apiVersion pins the REST API version: a new version cannot change the
// fields the node types read.
const apiVersion = "2022-11-28"

// NewService declares GitHub and its node types, calling the API at apiURL.
func NewService(apiURL string) node.Service {
	apiURL = strings.TrimSuffix(apiURL, "/")
	return node.Service{
		Spec: node.ServiceSpec{
			ID:           "github",
			Name:         node.Text{"en": "GitHub", "fr": "GitHub"},
			Description:  node.Text{"en": "Issues of your public repositories", "fr": "Issues de vos dépôts publics"},
			Subscription: node.SubscriptionOAuth2,
		},
		Actions:   []node.Action{issueOpened{apiURL: apiURL}},
		Reactions: []node.Reaction{commentIssue{apiURL: apiURL}},
	}
}
