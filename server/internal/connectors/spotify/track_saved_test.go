package spotify_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"area/server/internal/connectors/spotify"
	"area/server/internal/node"
)

const trackSaved = "spotify.track_saved"

var since = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

// savedJSON is one item of GET /me/tracks, saved minutes after since.
func savedJSON(id string, minutes int) string {
	added := since.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339)
	return fmt.Sprintf(`{"added_at": %q, "track": {"id": %q, "name": "Song %s",
		"uri": "spotify:track:%s", "external_urls": {"spotify": "https://open.spotify.com/track/%s"},
		"artists": [{"name": "Daft Punk"}, {"name": "Pharrell Williams"}], "album": {"name": "Random Access Memories"},
		"is_local": false}}`, added, id, id, id, id)
}

// savedPage is a page of GET /me/tracks, with next as its next page.
func savedPage(next string, items ...string) string {
	nextJSON := "null"
	if next != "" {
		nextJSON = fmt.Sprintf("%q", next)
	}
	return fmt.Sprintf(`{"items": [%s], "next": %s}`, strings.Join(items, ","), nextJSON)
}

func respond(w io.Writer, body string) { _, _ = io.WriteString(w, body) }

func registry(t *testing.T, apiURL string) *node.Registry {
	t.Helper()
	reg, err := node.NewRegistry(spotify.NewService(apiURL))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return reg
}

func poll(t *testing.T, apiURL string) (node.PollResult, error) {
	t.Helper()
	return registry(t, apiURL).Poll(context.Background(), trackSaved, map[string]any{}, since, node.Call{HTTP: http.DefaultClient})
}

// A base62 id of 22 characters, as Spotify gives them.
const (
	idA = "4uLU6hMCjMI75M1A2tKUQC"
	idB = "0DiWol3AO6WpXZgp0goxAV"
	idC = "6rqhFgbbKwnb9MLmUQDhG6"
)

func TestPollPublishesTheTracksSavedSinceTheCursor(t *testing.T) {
	var path, query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.Path, r.URL.RawQuery
		respond(w, savedPage("", savedJSON(idA, 5), savedJSON(idB, 0), savedJSON(idC, -3)))
	}))
	defer server.Close()

	got, err := poll(t, server.URL)

	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if path != "/me/tracks" || query != "limit=50" {
		t.Errorf("request = %s?%s", path, query)
	}
	outputs := func(id string) node.Values {
		return node.Values{
			"track": "Song " + id, "artist": "Daft Punk, Pharrell Williams", "album": "Random Access Memories",
			"track_url": "https://open.spotify.com/track/" + id, "track_uri": "spotify:track:" + id,
		}
	}
	want := []node.Occurrence{
		{ID: idA + "@2026-12-23T10:05:00Z", At: since.Add(5 * time.Minute), Outputs: outputs(idA)},
		{ID: idB + "@2026-12-23T10:00:00Z", At: since, Outputs: outputs(idB)},
	}
	if !reflect.DeepEqual(got.Occurrences, want) || len(got.Rejected) != 0 {
		t.Fatalf("Poll() = %+v, want %+v", got, want)
	}
}

// The order of the list is not documented: Poll reads the next page while
// the current one holds a track saved since the cursor, and stops at the
// first page that holds none.
func TestPollReadsThePagesUntilOneIsOlderThanTheCursor(t *testing.T) {
	var calls atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			respond(w, savedPage(server.URL+"/me/tracks?offset=50&limit=50", savedJSON(idA, 2)))
		case 2:
			if r.URL.RawQuery != "offset=50&limit=50" {
				t.Errorf("second page = %s", r.URL.RawQuery)
			}
			respond(w, savedPage(server.URL+"/me/tracks?offset=100&limit=50", savedJSON(idB, -1), savedJSON(idC, 1)))
		case 3:
			respond(w, savedPage(server.URL+"/me/tracks?offset=150&limit=50", savedJSON("1111111111111111111111", -10)))
		default:
			t.Error("a page past the first one older than the cursor was read")
			respond(w, savedPage(""))
		}
	}))
	defer server.Close()

	got, err := poll(t, server.URL)

	if err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if len(got.Occurrences) != 2 || got.Occurrences[0].ID != idA+"@2026-12-23T10:02:00Z" || got.Occurrences[1].ID != idC+"@2026-12-23T10:01:00Z" {
		t.Fatalf("Poll() = %+v, want %s then %s", got.Occurrences, idA, idC)
	}
	if calls.Load() != 3 {
		t.Fatalf("%d pages read, want 3", calls.Load())
	}
}

// A page past the bound is not read: a next link that loops stops.
func TestPollStopsAfterTheLastAllowedPage(t *testing.T) {
	var calls atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		respond(w, savedPage(server.URL+"/me/tracks?limit=50", savedJSON(idA, 1)))
	}))
	defer server.Close()

	if _, err := poll(t, server.URL); err != nil {
		t.Fatalf("Poll() error = %v", err)
	}
	if calls.Load() != spotify.MaxPages {
		t.Fatalf("%d pages read, want %d", calls.Load(), spotify.MaxPages)
	}
}

// A next page on another host would receive the user's token: refused.
func TestPollRefusesANextPageOnAnotherHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		respond(w, savedPage("https://evil.example/me/tracks?offset=50", savedJSON(idA, 1)))
	}))
	defer server.Close()

	_, err := poll(t, server.URL)

	var failure *node.Error
	if !errors.As(err, &failure) || failure.Code != node.CodeInvalidResponse || failure.Retryable {
		t.Fatalf("Poll() error = %v, want a permanent invalid_response", err)
	}
}

// A local file has no id nor link on Spotify: it is not an occurrence.
func TestPollSkipsALocalFile(t *testing.T) {
	local := fmt.Sprintf(`{"added_at": %q, "track": {"id": null, "name": "My recording", "uri": "spotify:local:::My+recording:120",
		"external_urls": {}, "artists": [], "album": {"name": ""}, "is_local": true}}`, since.Add(time.Minute).Format(time.RFC3339))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		respond(w, savedPage("", local, savedJSON(idA, 0)))
	}))
	defer server.Close()

	got, err := poll(t, server.URL)

	if err != nil || len(got.Occurrences) != 1 || got.Occurrences[0].ID != idA+"@2026-12-23T10:00:00Z" || len(got.Rejected) != 0 {
		t.Fatalf("Poll() = %+v, %v, want only %s", got, err, idA)
	}
}

func TestPollClassifiesTheFailuresOfSpotify(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		code      string
		temporary bool
	}{
		{"an expired token", http.StatusUnauthorized, `{"error": {"status": 401, "message": "The access token expired"}}`, node.CodeTokenRejected, false},
		{"an account outside the app", http.StatusForbidden, `{"error": {"status": 403, "message": "User not registered in the Developer Dashboard"}}`, node.CodeForbidden, false},
		{"the rate limit", http.StatusTooManyRequests, `{"error": {"status": 429, "message": "API rate limit exceeded"}}`, node.CodeRateLimited, true},
		{"the quota of the app", http.StatusTooManyRequests, `{"error": {"status": 429, "message": "Quota exceeded", "reason": "QUOTA_EXCEEDED"}}`, node.CodeRateLimited, false},
		{"a failure of Spotify", http.StatusBadGateway, ``, node.CodeServiceUnavailable, true},
		{"an answer that is not JSON", http.StatusOK, `<html>`, node.CodeInvalidResponse, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				respond(w, tt.body)
			}))
			defer server.Close()

			_, err := poll(t, server.URL)

			var failure *node.Error
			if !errors.As(err, &failure) || failure.Code != tt.code || failure.Retryable != tt.temporary {
				t.Fatalf("Poll() error = %v, want %s, temporary %t", err, tt.code, tt.temporary)
			}
		})
	}
}
