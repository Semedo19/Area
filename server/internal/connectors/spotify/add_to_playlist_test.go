package spotify_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"area/server/internal/node"
)

const addToPlaylist = "spotify.add_to_playlist"

const playlistID = "37i9dQZF1DXcBWIGoYBM5M"

// fakePlaylist is a fake POST /playlists/{id}/items that records what it
// received.
type fakePlaylist struct {
	path, contentType string
	body              map[string]any
	calls             atomic.Int32
}

func (f *fakePlaylist) server(t *testing.T, status int, answer string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		f.path, f.contentType = r.URL.Path, r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&f.body); err != nil {
			t.Errorf("request body: %v", err)
		}
		w.WriteHeader(status)
		respond(w, answer)
	}))
	t.Cleanup(server.Close)
	return server
}

func execute(t *testing.T, apiURL string, params map[string]any) (node.Values, error) {
	t.Helper()
	return registry(t, apiURL).Execute(context.Background(), addToPlaylist, params, node.Call{HTTP: http.DefaultClient})
}

func add(playlist, track string) map[string]any {
	return map[string]any{"playlist": playlist, "track": track}
}

func TestExecuteAddsTheTrackToThePlaylist(t *testing.T) {
	var fake fakePlaylist
	server := fake.server(t, http.StatusCreated, `{"snapshot_id": "AAAAB8C1Yk"}`)

	got, err := execute(t, server.URL, add(playlistID, "spotify:track:"+idA))

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if fake.path != "/playlists/"+playlistID+"/items" || fake.contentType != "application/json" {
		t.Errorf("request = %s, Content-Type %q", fake.path, fake.contentType)
	}
	if want := map[string]any{"uris": []any{"spotify:track:" + idA}}; !reflect.DeepEqual(fake.body, want) {
		t.Errorf("body = %v, want %v", fake.body, want)
	}
	if want := (node.Values{"snapshot_id": "AAAAB8C1Yk"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Execute() = %v, want %v", got, want)
	}
}

// The playlist and the track are accepted as the links that Spotify's share
// button copies, and as URIs.
func TestExecuteReadsTheLinksOfSpotify(t *testing.T) {
	tests := []struct{ name, playlist, track string }{
		{"links", "https://open.spotify.com/playlist/" + playlistID + "?si=abc123", "https://open.spotify.com/track/" + idA + "?si=def456"},
		{"links with a language", "https://open.spotify.com/intl-fr/playlist/" + playlistID, "https://open.spotify.com/intl-fr/track/" + idA},
		{"URIs", "spotify:playlist:" + playlistID, "spotify:track:" + idA},
		{"a bare playlist id", playlistID, "spotify:track:" + idA},
		{"spaces around", " " + playlistID + "\n", " spotify:track:" + idA + " "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fake fakePlaylist
			server := fake.server(t, http.StatusCreated, `{"snapshot_id": "x"}`)

			if _, err := execute(t, server.URL, add(tt.playlist, tt.track)); err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if fake.path != "/playlists/"+playlistID+"/items" || !reflect.DeepEqual(fake.body["uris"], []any{"spotify:track:" + idA}) {
				t.Fatalf("request = %s %v", fake.path, fake.body)
			}
		})
	}
}

// What is neither a link nor a URI of the right kind is refused before any
// call: the id goes into a URL path.
func TestValidateRefusesWhatIsNotAPlaylistOrATrack(t *testing.T) {
	tests := []struct{ name, playlist, track, param string }{
		{"a playlist path", "../me/tracks", "spotify:track:" + idA, "playlist"},
		{"an album as the playlist", "https://open.spotify.com/album/" + playlistID, "spotify:track:" + idA, "playlist"},
		{"a link of another host", "https://evil.example/playlist/" + playlistID, "spotify:track:" + idA, "playlist"},
		{"an id too short", "37i9dQZF1DX", "spotify:track:" + idA, "playlist"},
		{"an album as the track", playlistID, "spotify:album:" + idA, "track"},
		{"a bare track id", playlistID, idA, "track"},
		{"an empty track", playlistID, "", "track"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fake fakePlaylist
			server := fake.server(t, http.StatusCreated, `{"snapshot_id": "x"}`)

			_, err := execute(t, server.URL, add(tt.playlist, tt.track))

			var failure *node.Error
			if !errors.As(err, &failure) || failure.Retryable {
				t.Fatalf("Execute() error = %v, want a permanent failure on %s", err, tt.param)
			}
			if fake.calls.Load() != 0 {
				t.Fatal("Spotify was called")
			}
			if problems := registry(t, server.URL).ValidateParams(node.KindReaction, addToPlaylist, add(tt.playlist, tt.track)); len(problems) == 0 {
				t.Fatalf("ValidateParams() = no problem, want one on %s", tt.param)
			}
		})
	}
}

func TestExecuteClassifiesTheFailuresOfSpotify(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		code      string
		retryable bool
	}{
		{"a playlist of someone else", http.StatusForbidden, `{"error": {"status": 403, "message": "Forbidden"}}`, node.CodeForbidden, false},
		{"an unknown playlist", http.StatusNotFound, `{"error": {"status": 404, "message": "Not found"}}`, node.CodeNotFound, false},
		{"the quota of the app", http.StatusTooManyRequests, `{"error": {"status": 429, "reason": "QUOTA_EXCEEDED"}}`, node.CodeRateLimited, false},
		{"an answer without snapshot", http.StatusCreated, `[]`, node.CodeInvalidResponse, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fake fakePlaylist
			server := fake.server(t, tt.status, tt.body)

			_, err := execute(t, server.URL, add(playlistID, "spotify:track:"+idA))

			var failure *node.Error
			if !errors.As(err, &failure) || failure.Code != tt.code || failure.Retryable != tt.retryable {
				t.Fatalf("Execute() error = %v, want %s, retryable %t", err, tt.code, tt.retryable)
			}
		})
	}
}
