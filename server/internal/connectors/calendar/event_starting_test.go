package calendar_test

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"area/server/internal/node"
)

const eventStarting = "calendar.event_starting"

// now is the current second: Google Calendar ignores the fractions.
func now() time.Time { return time.Now().UTC().Truncate(time.Second) }

// eventJSON is an event that starts at t, with more fields.
func eventJSON(id string, t time.Time, more string) string {
	return fmt.Sprintf(`{"id": %q, "status": "confirmed", "htmlLink": "https://calendar.example/%s",
		"start": {"dateTime": %q}%s}`, id, id, t.Format(time.RFC3339), more)
}

func listJSON(events ...string) answer {
	return answer{http.StatusOK, `{"items": [` + strings.Join(events, ",") + `]}`}
}

func poll(t *testing.T, since time.Time, params map[string]any, answers ...answer) ([]received, node.PollResult, error) {
	t.Helper()
	requests, reg, call := fakeCalendar(t, answers...)
	result, err := reg.Poll(context.Background(), eventStarting, params, since, call)
	return *requests, result, err
}

func ids(result node.PollResult) []any {
	out := []any{}
	for _, occ := range result.Occurrences {
		out = append(out, occ.Outputs["event_id"])
	}
	return out
}

func TestEventStartingPublishesTheEvent(t *testing.T) {
	since := now().Add(-time.Minute)
	start := now().Add(10 * time.Minute)
	// Google answers in the time zone of the calendar.
	inParis := start.In(time.FixedZone("", 3600))

	before := now()
	requests, result, err := poll(t, since, map[string]any{"minutes": 15.0},
		listJSON(eventJSON("e1", inParis, `, "summary": "Point d'équipe", "location": "Salle 3"`)))
	after := now()

	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	want := []node.Occurrence{{ID: "e1@" + start.Format(time.RFC3339), At: start, Outputs: node.Values{
		"title": "Point d'équipe", "start": start, "location": "Salle 3",
		"link": "https://calendar.example/e1", "event_id": "e1",
	}}}
	if !reflect.DeepEqual(result.Occurrences, want) || len(result.Rejected) != 0 {
		t.Fatalf("Poll() = %+v, want %+v", result, want)
	}
	if len(requests) != 1 {
		t.Fatalf("%d calls, want 1", len(requests))
	}
	got := requests[0]
	if got.route != "GET /calendars/primary/events" || got.auth != "Bearer "+tokenCanary {
		t.Errorf("request = %+v, want the main calendar with the token of the user", got)
	}
	// Each occurrence of a recurring event is an event of its own.
	if got.query.Get("singleEvents") != "true" || got.query.Get("orderBy") != "startTime" {
		t.Errorf("query = %v, want single events by start", got.query)
	}
	if timeMin, err := time.Parse(time.RFC3339, got.query.Get("timeMin")); err != nil || !timeMin.Before(since) {
		t.Errorf("timeMin = %v, %v, want it before %v", timeMin, err, since)
	}
	timeMax, err := time.Parse(time.RFC3339, got.query.Get("timeMax"))
	if err != nil || timeMax.Before(before.Add(15*time.Minute)) || timeMax.After(after.Add(15*time.Minute)) {
		t.Errorf("timeMax = %v, %v, want 15 minutes from now", timeMax, err)
	}
}

func TestEventStartingLeavesOutWhatDoesNotStart(t *testing.T) {
	since := now().Add(-time.Minute)
	soon := now().Add(5 * time.Minute)

	_, result, err := poll(t, since, map[string]any{"minutes": 15.0}, listJSON(
		// Already started: timeMin is about the end of the event.
		eventJSON("ongoing", since.Add(-time.Second), ""),
		eventJSON("edge", since, ""),
		`{"id": "all-day", "status": "confirmed", "start": {"date": "2026-12-29"}}`,
		eventJSON("cancelled", soon, `, "status": "cancelled"`),
		eventJSON("declined", soon, `, "attendees": [{"self": true, "responseStatus": "declined"}]`),
		eventJSON("declined-by-another", soon, `, "attendees": [{"responseStatus": "declined"}]`),
		eventJSON("accepted", soon, `, "attendees": [{"self": true, "responseStatus": "accepted"}]`),
	))

	if err != nil || len(result.Rejected) != 0 {
		t.Fatalf("Poll() = %+v, %v", result, err)
	}
	if got := ids(result); !reflect.DeepEqual(got, []any{"edge", "declined-by-another", "accepted"}) {
		t.Fatalf("found %v, want edge, declined-by-another and accepted", got)
	}
}

// A workflow that creates an event at {{ trigger.start }} would otherwise
// start itself again, without end.
func TestEventStartingLeavesOutTheEventsOfAREA(t *testing.T) {
	requests, _, err := create(t, created, newEvent(nil))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	mark := sentEvent(t, requests)["extendedProperties"]
	if mark == nil {
		t.Fatalf("body = %s, want the mark of AREA", requests[0].body)
	}
	soon := now().Add(5 * time.Minute)

	_, result, err := poll(t, now(), map[string]any{"minutes": 15.0}, listJSON(
		eventJSON("area", soon, `, "extendedProperties": `+toJSON(t, mark)),
		eventJSON("human", soon, `, "extendedProperties": {"private": {"other": "app"}}`),
	))

	if err != nil || !reflect.DeepEqual(ids(result), []any{"human"}) {
		t.Fatalf("Poll() = %+v, %v, want the event of the human alone", result, err)
	}
}

// Moved, an event starts at another time: it is another occurrence.
func TestEventStartingFindsAMovedEventAgain(t *testing.T) {
	soon := now().Add(5 * time.Minute)

	_, result, err := poll(t, now(), map[string]any{"minutes": 60.0},
		listJSON(eventJSON("e1", soon, ""), eventJSON("e1", soon.Add(time.Minute), "")))

	if err != nil || len(result.Occurrences) != 2 || result.Occurrences[0].ID == result.Occurrences[1].ID {
		t.Fatalf("Poll() = %+v, %v, want two occurrences", result, err)
	}
}

// The optional keys are then missing, not empty (ADR 0009).
func TestEventStartingWithoutATitleNorAPlace(t *testing.T) {
	start := now()

	_, result, err := poll(t, start, map[string]any{"minutes": 15.0}, listJSON(eventJSON("e1", start, "")))

	want := node.Values{"start": start, "link": "https://calendar.example/e1", "event_id": "e1"}
	if err != nil || len(result.Occurrences) != 1 || !reflect.DeepEqual(result.Occurrences[0].Outputs, want) {
		t.Fatalf("Poll() = %+v, %v, want the outputs %v", result, err, want)
	}
}

// Without an id or a start, the event is rejected, which the scheduler logs,
// rather than lost in silence. It does not hold back the others.
func TestEventStartingRejectsAnIncompleteEvent(t *testing.T) {
	_, result, err := poll(t, now(), map[string]any{"minutes": 15.0}, listJSON(
		eventJSON("", now(), ""),
		`{"id": "no-start", "htmlLink": "https://calendar.example/1"}`,
		`{"id": "bad-start", "htmlLink": "https://calendar.example/1", "start": {"dateTime": "tomorrow"}}`,
		eventJSON("e1", now().Add(time.Minute), "")))

	if err != nil || !reflect.DeepEqual(ids(result), []any{"e1"}) || len(result.Rejected) != 3 {
		t.Fatalf("Poll() = %+v, %v, want e1, and three rejected", result, err)
	}
}

// Google may give an empty page before the last one.
func TestEventStartingFollowsThePages(t *testing.T) {
	requests, result, err := poll(t, now(), map[string]any{"minutes": 15.0},
		answer{http.StatusOK, `{"items": [], "nextPageToken": "p 2"}`},
		listJSON(eventJSON("e1", now().Add(time.Minute), "")))

	if err != nil || !reflect.DeepEqual(ids(result), []any{"e1"}) {
		t.Fatalf("Poll() = %+v, %v, want e1", result, err)
	}
	if len(requests) != 2 || requests[0].query.Has("pageToken") || requests[1].query.Get("pageToken") != "p 2" {
		t.Fatalf("requests = %+v, want two pages", requests)
	}
}

func TestEventStartingBoundsThePages(t *testing.T) {
	requests, _, err := poll(t, now(), map[string]any{"minutes": 15.0},
		answer{http.StatusOK, `{"nextPageToken": "again"}`})

	if err != nil || len(requests) != 4 {
		t.Fatalf("%d calls, %v, want 4", len(requests), err)
	}
}

func TestEventStartingRefusesADelayOutOfBounds(t *testing.T) {
	for _, minutes := range []float64{-1, 0, 1.5, 10081} {
		requests, _, err := poll(t, now(), map[string]any{"minutes": minutes}, listJSON())

		wantFailure(t, err, node.CodeInvalidParams, false)
		if len(requests) != 0 {
			t.Errorf("%v minutes: %d calls, want none", minutes, len(requests))
		}
	}
}

// The database takes 512 characters (00012): past it, the whole poll would fail,
// again and again. Google accepts ids of 1024.
func TestEventStartingShortensALongID(t *testing.T) {
	long := strings.Repeat("a", 1024)
	start := now().Add(time.Minute)

	_, result, err := poll(t, now(), map[string]any{"minutes": 15.0},
		listJSON(eventJSON(long, start, ""), eventJSON(long[1:], start, "")))

	if err != nil || !reflect.DeepEqual(ids(result), []any{long, long[1:]}) {
		t.Fatalf("Poll() = %+v, %v, want both events", result, err)
	}
	a, b := result.Occurrences[0].ID, result.Occurrences[1].ID
	if len(a) > 512 || a == b {
		t.Fatalf("occurrence ids %q and %q, want two short ones", a, b)
	}
}
