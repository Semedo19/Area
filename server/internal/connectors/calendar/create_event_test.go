package calendar_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"testing"

	"area/server/internal/node"
)

const createEvent = "calendar.create_event"

var created = answer{http.StatusOK, `{"id": "e9", "status": "confirmed", "htmlLink": "https://calendar.example/e9"}`}

// newEvent returns valid parameters, with changes.
func newEvent(changes map[string]any) map[string]any {
	params := map[string]any{"title": "Traiter le bug", "start": "2027-01-04T09:00:00+01:00", "duration": 90.0}
	maps.Copy(params, changes)
	return params
}

func create(t *testing.T, a answer, params map[string]any) ([]received, node.Values, error) {
	t.Helper()
	requests, reg, call := fakeCalendar(t, a)
	out, err := reg.Execute(context.Background(), createEvent, params, call)
	return *requests, out, err
}

// sentEvent decodes the body of the only request.
func sentEvent(t *testing.T, requests []received) map[string]any {
	t.Helper()
	if len(requests) != 1 {
		t.Fatalf("%d calls, want 1", len(requests))
	}
	var event map[string]any
	if err := json.Unmarshal([]byte(requests[0].body), &event); err != nil {
		t.Fatalf("body %q: %v", requests[0].body, err)
	}
	return event
}

func toJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestCreateEvent(t *testing.T) {
	requests, out, err := create(t, created, newEvent(map[string]any{
		"calendar": "team@group.calendar.google.com", "description": "https://example.com/issues/1",
	}))

	if want := (node.Values{"event_id": "e9", "link": "https://calendar.example/e9"}); err != nil || !reflect.DeepEqual(out, want) {
		t.Fatalf("Execute() = %v, %v, want %v", out, err, want)
	}
	want := map[string]any{
		"summary":            "Traiter le bug",
		"description":        "https://example.com/issues/1",
		"start":              map[string]any{"dateTime": "2027-01-04T09:00:00+01:00"},
		"end":                map[string]any{"dateTime": "2027-01-04T10:30:00+01:00"},
		"extendedProperties": map[string]any{"private": map[string]any{"areaReaction": "calendar.create_event"}},
	}
	if got := sentEvent(t, requests); !reflect.DeepEqual(got, want) {
		t.Errorf("event = %v, want %v", got, want)
	}
	if got := requests[0]; got.route != "POST /calendars/team@group.calendar.google.com/events" ||
		got.auth != "Bearer "+tokenCanary || got.contentType != "application/json" {
		t.Errorf("request = %+v, want a JSON POST with the token of the user", got)
	}
}

// A description made of a missing key path is empty (ADR 0009): the event
// then has none.
func TestCreateEventOnTheMainCalendarWithoutADescription(t *testing.T) {
	requests, _, err := create(t, created, newEvent(map[string]any{"description": ""}))

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := requests[0].route; got != "POST /calendars/primary/events" {
		t.Errorf("route = %q, want the main calendar", got)
	}
	if event := sentEvent(t, requests); event["description"] != nil {
		t.Errorf("event = %v, want no description", event)
	}
}

func TestCreateEventRefusesBadParams(t *testing.T) {
	for name, changes := range map[string]map[string]any{
		"blank title":        {"title": " "},
		"no duration":        {"duration": 0.0},
		"half a minute":      {"duration": 0.5},
		"more than a week":   {"duration": 10081.0},
		"start not a date":   {"start": "tomorrow"},
		"start without zone": {"start": "2027-01-04T09:00:00"},
	} {
		t.Run(name, func(t *testing.T) {
			requests, _, err := create(t, created, newEvent(changes))

			wantFailure(t, err, node.CodeInvalidParams, false)
			if len(requests) != 0 {
				t.Errorf("%d calls, want none", len(requests))
			}
		})
	}
}

func TestCreateEventRefusesAnAnswerWithoutAnID(t *testing.T) {
	_, _, err := create(t, answer{http.StatusOK, `{"htmlLink": "https://calendar.example/e9"}`}, newEvent(nil))

	wantFailure(t, err, node.CodeInvalidResponse, false)
}
