package calendar

import (
	"context"
	"strings"
	"time"

	"area/server/internal/node"
)

// createEvent creates an event in a calendar of the user, without guests. Its
// parameters usually come from the nodes before it: {{ trigger.date }}, and a
// title and a description with key paths (ADR 0009).
//
// A retry may create the event twice, when Google created it but the run saw
// a temporary failure: a timeout that lost the answer, or a 5xx sent after the
// event was written. ADR 0013 accepts that limit.
type createEvent struct {
	apiURL string
}

func (createEvent) Spec() node.Spec {
	return node.Spec{
		ID:          createEventID,
		Name:        node.Text{"en": "Create an event", "fr": "Créer un événement"},
		Description: node.Text{"en": "Creates an event in one of your calendars", "fr": "Crée un événement dans un de vos agendas"},
		Params: []node.Param{
			calendarParam(),
			{
				ID: "title", Type: node.TypeString, Required: true,
				Name:        node.Text{"en": "Title", "fr": "Titre"},
				Description: node.Text{"en": "The title of the event.", "fr": "Le titre de l'événement."},
			},
			{
				ID: "start", Type: node.TypeDatetime, Required: true,
				Name: node.Text{"en": "Start", "fr": "Début"},
				Description: node.Text{
					"en": "A date given by a previous node, or a date with its time zone, such as 2027-01-04T09:00:00+01:00.",
					"fr": "Une date donnée par un nœud précédent, ou une date avec son fuseau horaire, par exemple 2027-01-04T09:00:00+01:00.",
				},
			},
			{
				ID: "duration", Type: node.TypeNumber, Required: true,
				Name: node.Text{"en": "Duration in minutes", "fr": "Durée en minutes"},
				Description: node.Text{
					"en": "A whole number, such as 30, up to 10080 (one week).",
					"fr": "Un nombre entier, par exemple 30, jusqu'à 10080 (une semaine).",
				},
			},
			{
				ID: "description", Type: node.TypeString,
				Name:        node.Text{"en": "Description", "fr": "Description"},
				Description: node.Text{"en": "The text of the event, if any.", "fr": "Le texte de l'événement, s'il y en a un."},
			},
		},
		Outputs: []node.Output{
			{ID: "event_id", Type: node.TypeString, Name: node.Text{"en": "Event id", "fr": "Identifiant de l'événement"}},
			{ID: "link", Type: node.TypeString, Name: node.Text{"en": "Event link", "fr": "Lien de l'événement"}},
		},
	}
}

// Validate checks the literal values when a workflow is saved, and the final
// ones before Execute: a title made only of missing key paths is then empty
// (ADR 0009), and the event would say nothing.
func (createEvent) Validate(params node.Values) []node.ParamError {
	problems := append(checkCalendar(params), checkMinutes(params, "duration")...)
	if title, ok := params["title"].(string); ok && strings.TrimSpace(title) == "" {
		problems = append(problems, node.ParamError{Param: "title", Reason: "must not be empty"})
	}
	return problems
}

// newEvent is the body of events.insert.
type newEvent struct {
	Summary            string            `json:"summary"`
	Description        string            `json:"description,omitempty"`
	Start              moment            `json:"start"`
	End                moment            `json:"end"`
	ExtendedProperties privateProperties `json:"extendedProperties"`
}

// moment is a date with its offset: Google then needs no time zone.
type moment struct {
	DateTime string `json:"dateTime"`
}

type privateProperties struct {
	Private map[string]string `json:"private"`
}

// Execute creates the event through events.insert.
func (c createEvent) Execute(ctx context.Context, in node.ExecInput) (node.Values, error) {
	title, _ := in.Params["title"].(string)
	description, _ := in.Params["description"].(string)
	start, _ := in.Params["start"].(time.Time)
	minutes, _ := in.Params["duration"].(float64)
	end := start.Add(time.Duration(minutes) * time.Minute)

	var created struct {
		ID       string `json:"id"`
		HTMLLink string `json:"htmlLink"`
	}
	failure := post(ctx, in.HTTP, eventsURL(c.apiURL, in.Params), newEvent{
		Summary:            title,
		Description:        description,
		Start:              moment{start.Format(time.RFC3339)},
		End:                moment{end.Format(time.RFC3339)},
		ExtendedProperties: privateProperties{map[string]string{reactionProperty: createEventID}},
	}, &created)
	if failure != nil {
		return nil, failure
	}
	if created.ID == "" || created.HTMLLink == "" {
		return nil, node.Permanent(node.CodeInvalidResponse, "the created event has no id or no link")
	}
	return node.Values{"event_id": created.ID, "link": created.HTMLLink}, nil
}
