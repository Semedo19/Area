package calendar

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"slices"
	"strconv"
	"time"

	"area/server/internal/node"
)

const (
	// pageSize is the largest page asked for, the default of Google.
	pageSize = 250
	// maxPages bounds one poll. Google may give a page that is not full, even
	// empty, before the last one. The events come by start: those past the
	// last page are the furthest, and a later poll finds them.
	maxPages = 4
	// maxOccurrenceID is the longest occurrence id the database takes
	// (00012); an event id may have 1024 characters.
	maxOccurrenceID = 512
)

// eventFields are the only fields asked for: the description and the guests
// of 250 events could pass the size limit of an answer.
const eventFields = "nextPageToken,items(id,status,summary,location,htmlLink,start,attendees(self,responseStatus),extendedProperties/private)"

// eventStarting detects the events that start within some minutes, by polling
// the events of the interval (ADR 0010). The occurrence id is the id of the
// event and its start, and its date is the start:
//   - an event read again by the next polls starts no second run;
//   - a moved event is another occurrence, and starts another run;
//   - an event that started while the polling was stopped is still found, and
//     one that started before the activation of the workflow is ignored;
//   - an event already within the delay when the workflow is activated starts
//     it at once. Deactivated then activated again before that event starts,
//     the workflow thus runs twice for it.
type eventStarting struct {
	apiURL string
}

func (eventStarting) Spec() node.Spec {
	return node.Spec{
		ID:   "calendar.event_starting",
		Name: node.Text{"en": "Event starting soon", "fr": "Événement imminent"},
		Description: node.Text{
			"en": "An event of your calendar starts soon. All-day events, those you declined and those created by AREA never match.",
			"fr": "Un événement de votre agenda commence bientôt. Les événements sur la journée entière, ceux que vous avez refusés et ceux qu'AREA crée ne correspondent jamais.",
		},
		Params: []node.Param{
			calendarParam(),
			{
				ID: "minutes", Type: node.TypeNumber, Required: true,
				Name: node.Text{"en": "Minutes before the start", "fr": "Minutes avant le début"},
				Description: node.Text{
					"en": "A whole number, such as 15, up to 10080 (one week).",
					"fr": "Un nombre entier, par exemple 15, jusqu'à 10080 (une semaine).",
				},
			},
		},
		Outputs: []node.Output{
			// An event may have no title, nor a place (ADR 0009).
			{ID: "title", Type: node.TypeString, Optional: true, Name: node.Text{"en": "Title", "fr": "Titre"}},
			{ID: "start", Type: node.TypeDatetime, Name: node.Text{"en": "Start", "fr": "Début"}},
			{ID: "location", Type: node.TypeString, Optional: true, Name: node.Text{"en": "Place", "fr": "Lieu"}},
			{ID: "link", Type: node.TypeString, Name: node.Text{"en": "Event link", "fr": "Lien de l'événement"}},
			{ID: "event_id", Type: node.TypeString, Name: node.Text{"en": "Event id", "fr": "Identifiant de l'événement"}},
		},
	}
}

func (eventStarting) Validate(params node.Values) []node.ParamError {
	return append(checkCalendar(params), checkMinutes(params, "minutes")...)
}

// Poll lists the events that start between in.Since and the delay from now.
func (a eventStarting) Poll(ctx context.Context, in node.PollInput) ([]node.Occurrence, error) {
	minutes, _ := in.Params["minutes"].(float64)
	query := url.Values{
		// timeMin is an exclusive bound on the end of the events, not on their
		// start, which Poll checks itself: one second earlier keeps an event
		// without a duration.
		"timeMin": {in.Since.Add(-time.Second).UTC().Format(time.RFC3339)},
		"timeMax": {time.Now().Add(time.Duration(minutes) * time.Minute).UTC().Format(time.RFC3339)},
		// Each occurrence of a recurring event, rather than the series.
		"singleEvents": {"true"},
		"orderBy":      {"startTime"},
		// A place of work or a birthday is not something that starts.
		"eventTypes": {"default", "focusTime", "fromGmail", "outOfOffice"},
		// Past this number of guests, only the user is given: no other counts.
		"maxAttendees": {"1"},
		"maxResults":   {strconv.Itoa(pageSize)},
		"fields":       {eventFields},
	}
	found := []node.Occurrence{}
	for range maxPages {
		var page struct {
			Items         []event `json:"items"`
			NextPageToken string  `json:"nextPageToken"`
		}
		if failure := get(ctx, in.HTTP, eventsURL(a.apiURL, in.Params)+"?"+query.Encode(), &page); failure != nil {
			return nil, failure
		}
		for _, e := range page.Items {
			if e.expected() && (e.start().IsZero() || !e.start().Before(in.Since)) {
				found = append(found, e.occurrence())
			}
		}
		if page.NextPageToken == "" {
			break
		}
		query.Set("pageToken", page.NextPageToken)
	}
	return found, nil
}

// event holds the fields read from an event.
type event struct {
	ID       string  `json:"id"`
	Status   string  `json:"status"`
	Summary  *string `json:"summary"`
	Location *string `json:"location"`
	HTMLLink string  `json:"htmlLink"`
	Start    struct {
		// Date is set for an all-day event, DateTime for any other.
		Date     string `json:"date"`
		DateTime string `json:"dateTime"`
	} `json:"start"`
	Attendees          []attendee `json:"attendees"`
	ExtendedProperties struct {
		Private map[string]string `json:"private"`
	} `json:"extendedProperties"`
}

// attendee is a guest of an event. Self is true for the owner of the calendar.
type attendee struct {
	Self           bool   `json:"self"`
	ResponseStatus string `json:"responseStatus"`
}

// expected tells whether the user expects the event to start at some time: it
// is not over the whole day, nor cancelled, nor declined, nor made by AREA.
func (e event) expected() bool {
	_, madeByAREA := e.ExtendedProperties.Private[reactionProperty]
	return e.Start.Date == "" && e.Status != "cancelled" && !madeByAREA && !e.declined()
}

func (e event) declined() bool {
	return slices.ContainsFunc(e.Attendees, func(a attendee) bool {
		return a.Self && a.ResponseStatus == "declined"
	})
}

// start is when the event starts. Without a readable one, it is zero: the
// registry then rejects the occurrence, which the scheduler logs.
func (e event) start() time.Time {
	t, err := time.Parse(time.RFC3339, e.Start.DateTime)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

// occurrence publishes the keys of the declaration, and leaves out those the
// event does not have (ADR 0009). Without a link, which is not optional, the
// registry rejects the occurrence.
func (e event) occurrence() node.Occurrence {
	outputs := node.Values{"start": e.start(), "event_id": e.ID}
	if e.HTMLLink != "" {
		outputs["link"] = e.HTMLLink
	}
	if e.Summary != nil {
		outputs["title"] = *e.Summary
	}
	if e.Location != nil {
		outputs["location"] = *e.Location
	}
	return node.Occurrence{ID: e.occurrenceID(), At: e.start(), Outputs: outputs}
}

// occurrenceID is the id of the event and its start, or their hash when they
// are too long for the database. It is empty without an id: the registry then
// rejects the occurrence.
func (e event) occurrenceID() string {
	if e.ID == "" {
		return ""
	}
	id := e.ID + "@" + e.start().Format(time.RFC3339)
	if len(id) > maxOccurrenceID {
		sum := sha256.Sum256([]byte(id))
		return hex.EncodeToString(sum[:])
	}
	return id
}
