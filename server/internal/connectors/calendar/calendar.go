// Package calendar holds the Google Calendar service and its node types (#88).
// Users link it through the Google client of the application, with a
// Subscription of its own, apart from the one of Gmail (ADR 0008). The access
// token lasts 1 h, and the connectors renew it.
package calendar

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"

	"area/server/internal/node"
	"area/server/internal/outbound"
	"area/server/internal/secret"
)

// APIURL is the address of the Google Calendar API. Tests give a fake one to
// NewService.
const APIURL = "https://www.googleapis.com/calendar/v3"

// The client, for the link flow of the Subscriptions (ADR 0016). Its id and
// secret come from the environment (config.Google).
const (
	// AuthorizeURL is the consent page of Google. access_type=offline asks
	// for a refresh token, and prompt=consent for a new one at each link, as
	// for Gmail.
	AuthorizeURL = "https://accounts.google.com/o/oauth2/v2/auth?access_type=offline&prompt=consent"
	TokenURL     = "https://oauth2.googleapis.com/token" //nolint:gosec // a public endpoint, not a credential
)

// Scope lets the client read and write the events of the calendars that the
// user owns, for both node types. It gives no access to the calendars that
// others share with the user, nor to the settings of a calendar.
const Scope = "https://www.googleapis.com/auth/calendar.events.owned"

// The private property that marks the events of calendar.create_event, with
// the id of the node type. calendar.event_starting leaves them out: a workflow
// that creates an event at {{ trigger.start }} would otherwise start itself
// again, without end. It is private to the calendar, not to AREA: any
// workflow that polls this calendar sees it.
const (
	reactionProperty = "areaReaction"
	createEventID    = "calendar.create_event"
)

// maxMinutes bounds the parameters given in minutes, to one week.
const maxMinutes = 7 * 24 * 60

// primaryCalendar is how Google names the main calendar of the user.
const primaryCalendar = "primary"

// UserClient returns a copy of client that sends the delegated token of a
// user with every request to apiURL, and to no other scheme or host
// (outbound.HostClient). The connectors service gives this client to the
// Calendar nodes, which never read the token (ADR 0008). apiURL is an absolute
// URL, such as APIURL.
func UserClient(client *http.Client, apiURL string, token secret.Value) *http.Client {
	return outbound.HostClient(client, apiURL, func(h http.Header) {
		h.Set("Authorization", "Bearer "+token.Reveal())
	})
}

// NewService declares Google Calendar and its node types, calling the API at
// apiURL.
func NewService(apiURL string) node.Service {
	apiURL = strings.TrimSuffix(apiURL, "/")
	return node.Service{
		Spec: node.ServiceSpec{
			ID:           "calendar",
			Name:         node.Text{"en": "Google Calendar", "fr": "Google Agenda"},
			Description:  node.Text{"en": "The events of your Google calendars", "fr": "Les événements de vos agendas Google"},
			Subscription: node.SubscriptionOAuth2,
		},
		Actions:   []node.Action{eventStarting{apiURL: apiURL}},
		Reactions: []node.Reaction{createEvent{apiURL: apiURL}},
	}
}

// calendarParam is the calendar of both node types.
func calendarParam() node.Param {
	return node.Param{
		ID: "calendar", Type: node.TypeString,
		Name: node.Text{"en": "Calendar", "fr": "Agenda"},
		Description: node.Text{
			"en": "Empty for your main calendar. Otherwise the id of a calendar you own, given in its settings, such as abc123@group.calendar.google.com.",
			"fr": "Vide pour votre agenda principal. Sinon l'identifiant d'un agenda dont vous êtes propriétaire, donné dans ses paramètres, par exemple abc123@group.calendar.google.com.",
		},
	}
}

// checkCalendar refuses a blank id, which may come from a missing key path:
// the main calendar must not take its place without a word. It also refuses
// the two ids that would change the path of the request.
func checkCalendar(params node.Values) []node.ParamError {
	id, ok := params["calendar"].(string)
	if !ok {
		return nil
	}
	switch strings.TrimSpace(id) {
	case "", ".", "..":
		return []node.ParamError{{Param: "calendar", Reason: "must be the id of a calendar"}}
	}
	return nil
}

// checkMinutes checks a parameter given in minutes.
func checkMinutes(params node.Values, id string) []node.ParamError {
	if n, ok := params[id].(float64); ok && (n < 1 || n > maxMinutes || n != math.Trunc(n)) {
		return []node.ParamError{{Param: id, Reason: fmt.Sprintf("must be a whole number from 1 to %d", maxMinutes)}}
	}
	return nil
}

// eventsURL is the address of the events of the calendar in params.
func eventsURL(apiURL string, params node.Values) string {
	id, ok := params["calendar"].(string)
	if !ok {
		id = primaryCalendar
	}
	return apiURL + "/calendars/" + url.PathEscape(strings.TrimSpace(id)) + "/events"
}
