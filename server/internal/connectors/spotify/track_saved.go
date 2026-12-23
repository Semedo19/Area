package spotify

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"area/server/internal/node"
	"area/server/internal/outbound"
)

// pageSize is the largest page of GET /me/tracks.
const pageSize = 50

// MaxPages bounds one poll to 200 saved tracks, and a next link that loops
// to a few requests. Past it, older tracks are lost without a trace, as for
// GitHub: it matters only when the cursor stood still for long (ADR 0010).
const MaxPages = 4

// accountRefusals are the messages of a refused read of the saved tracks.
var accountRefusals = refusals{
	forbidden: "Spotify refused: the account must be one of the users of the Spotify app (README)",
	notFound:  "Spotify did not find the saved tracks of the account",
}

// trackSaved detects the tracks the user likes, by polling the list of the
// saved tracks (ADR 0010). Spotify does not document the order of the list.
// Within a page, Poll assumes none: it keeps every track saved since the
// cursor. Across pages, it assumes that the newest come first: it stops at the
// first page without a recent track, and would miss one further on. The
// occurrence id is the id of the track
// and the date it was saved: a track liked, unliked and liked again is a new
// occurrence.
type trackSaved struct {
	apiURL string
}

func (trackSaved) Spec() node.Spec {
	return node.Spec{
		ID:          "spotify.track_saved",
		Name:        node.Text{"en": "Liked song", "fr": "Titre liké"},
		Description: node.Text{"en": "You like a song on Spotify", "fr": "Vous likez un titre sur Spotify"},
		Outputs: []node.Output{
			{ID: "track", Type: node.TypeString, Name: node.Text{"en": "Title", "fr": "Titre"}},
			{ID: "artist", Type: node.TypeString, Name: node.Text{"en": "Artists", "fr": "Artistes"}},
			{ID: "album", Type: node.TypeString, Name: node.Text{"en": "Album", "fr": "Album"}},
			{ID: "track_url", Type: node.TypeString, Name: node.Text{"en": "Link", "fr": "Lien"}},
			{ID: "track_uri", Type: node.TypeString, Name: node.Text{"en": "Spotify URI", "fr": "URI Spotify"}},
		},
	}
}

func (trackSaved) Validate(node.Values) []node.ParamError { return nil }

func (a trackSaved) Poll(ctx context.Context, in node.PollInput) ([]node.Occurrence, error) {
	next := a.apiURL + "/me/tracks?limit=" + strconv.Itoa(pageSize)
	found := []node.Occurrence{}
	for pages := 0; next != "" && pages < MaxPages; pages++ {
		page, err := a.fetch(ctx, in.HTTP, next)
		if err != nil {
			return nil, err
		}
		recent := false
		for _, item := range page.Items {
			if item.AddedAt.Before(in.Since) {
				continue
			}
			recent = true
			if occurrence, ok := item.occurrence(); ok {
				found = append(found, occurrence)
			}
		}
		if !recent || page.Next == nil {
			break
		}
		// The link comes from the response: one on another host would
		// receive the user's token.
		if !strings.HasPrefix(*page.Next, a.apiURL+"/") {
			return nil, node.Permanent(node.CodeInvalidResponse, "the next page of the saved tracks is on another host")
		}
		next = *page.Next
	}
	return found, nil
}

// fetch reads one page of saved tracks.
func (a trackSaved) fetch(ctx context.Context, client *http.Client, pageURL string) (savedPage, error) {
	resp, err := call(ctx, client, http.MethodGet, pageURL, nil, accountRefusals)
	if err != nil {
		return savedPage{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	var page savedPage
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		return savedPage{}, outbound.DecodeFailure(err, "the saved tracks are not a JSON page of tracks")
	}
	return page, nil
}

// savedPage holds the fields read from a page of GET /me/tracks.
type savedPage struct {
	Items []savedTrack `json:"items"`
	Next  *string      `json:"next"`
}

type savedTrack struct {
	AddedAt time.Time `json:"added_at"`
	Track   struct {
		ID           *string                  `json:"id"`
		Name         string                   `json:"name"`
		URI          string                   `json:"uri"`
		ExternalURLs struct{ Spotify string } `json:"external_urls"`
		Artists      []struct{ Name string }  `json:"artists"`
		Album        struct{ Name string }    `json:"album"`
		IsLocal      bool                     `json:"is_local"`
	} `json:"track"`
}

// occurrence publishes the keys of the declaration, the artists joined by
// commas. A local file, which has no id nor link on Spotify, is not one.
func (s savedTrack) occurrence() (node.Occurrence, bool) {
	t := s.Track
	if t.IsLocal || t.ID == nil {
		return node.Occurrence{}, false
	}
	artists := make([]string, len(t.Artists))
	for i, artist := range t.Artists {
		artists[i] = artist.Name
	}
	at := s.AddedAt.UTC()
	return node.Occurrence{
		ID: *t.ID + "@" + at.Format(time.RFC3339),
		At: at,
		Outputs: node.Values{
			"track":     t.Name,
			"artist":    strings.Join(artists, ", "),
			"album":     t.Album.Name,
			"track_url": t.ExternalURLs.Spotify,
			"track_uri": t.URI,
		},
	}, true
}
