package spotify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"area/server/internal/node"
	"area/server/internal/outbound"
)

// spotifyID is the form of a Spotify id: 22 characters in base 62.
var spotifyID = regexp.MustCompile(`^[0-9A-Za-z]{22}$`)

// webHost is the host of the links that the share button of Spotify copies.
const webHost = "open.spotify.com"

// playlistRefusals are the messages of a refused addition.
var playlistRefusals = refusals{
	forbidden: "Spotify refused: the account must be one of the users of the Spotify app (README), and the playlist one it owns or edits with others",
	notFound:  "playlist not found: check its link",
}

// addToPlaylist adds a track at the end of a playlist. The track usually
// comes from the trigger: {{ trigger.track_uri }} (ADR 0009).
//
// A retry may add the track twice, when Spotify added it but the run saw a
// temporary failure: Spotify asks not to retry this call on a 5xx or a
// network failure. ADR 0013 accepts that limit, as for the comment of an
// issue on GitHub.
type addToPlaylist struct {
	apiURL string
}

func (addToPlaylist) Spec() node.Spec {
	return node.Spec{
		ID:          "spotify.add_to_playlist",
		Name:        node.Text{"en": "Add to a playlist", "fr": "Ajouter à une playlist"},
		Description: node.Text{"en": "Adds a song at the end of one of your playlists", "fr": "Ajoute un titre à la fin d'une de vos playlists"},
		Params: []node.Param{
			{
				ID: "playlist", Type: node.TypeString, Required: true,
				Name: node.Text{"en": "Playlist", "fr": "Playlist"},
				Description: node.Text{
					"en": "Its link, from Share > Copy link to playlist, its spotify:playlist: URI, or its id. One you own or edit with others.",
					"fr": "Son lien, depuis Partager > Copier le lien de la playlist, son URI spotify:playlist:, ou son identifiant. Une playlist que vous possédez ou modifiez à plusieurs.",
				},
			},
			{
				ID: "track", Type: node.TypeString, Required: true,
				Name: node.Text{"en": "Song", "fr": "Titre"},
				Description: node.Text{
					"en": "Its link or its spotify:track: URI, such as {{ trigger.track_uri }}.",
					"fr": "Son lien ou son URI spotify:track:, par exemple {{ trigger.track_uri }}.",
				},
			},
		},
		Outputs: []node.Output{
			{ID: "snapshot_id", Type: node.TypeString, Name: node.Text{"en": "Playlist version", "fr": "Version de la playlist"}},
		},
	}
}

// Validate checks the literal values when a workflow is saved, and the final
// ones before Execute: the id of the playlist goes into a URL path.
func (addToPlaylist) Validate(params node.Values) []node.ParamError {
	var problems []node.ParamError
	if playlist, ok := params["playlist"].(string); ok {
		if _, valid := playlistID(playlist); !valid {
			problems = append(problems, node.ParamError{Param: "playlist",
				Reason: "must be the link of a playlist, as https://open.spotify.com/playlist/<id>, spotify:playlist:<id>, or its id"})
		}
	}
	if track, ok := params["track"].(string); ok {
		if _, valid := trackURI(track); !valid {
			problems = append(problems, node.ParamError{Param: "track",
				Reason: "must be the link of a song, as https://open.spotify.com/track/<id>, or spotify:track:<id>"})
		}
	}
	return problems
}

func (r addToPlaylist) Execute(ctx context.Context, in node.ExecInput) (node.Values, error) {
	playlist, _ := in.Params["playlist"].(string)
	track, _ := in.Params["track"].(string)
	id, okPlaylist := playlistID(playlist)
	uri, okTrack := trackURI(track)
	if !okPlaylist || !okTrack {
		// The registry calls Validate first: only a value it let through.
		return nil, node.Permanent(node.CodeInvalidParams, "the playlist or the song is not a Spotify link")
	}
	resp, err := call(ctx, in.HTTP, http.MethodPost, r.apiURL+"/playlists/"+id+"/items",
		map[string][]string{"uris": {uri}}, playlistRefusals)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	var added struct {
		SnapshotID string `json:"snapshot_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&added); err != nil {
		return nil, outbound.DecodeFailure(err, "the answer of the addition is not a JSON object")
	}
	// An empty version counts as missing: the registry then fails the node.
	out := node.Values{}
	if added.SnapshotID != "" {
		out["snapshot_id"] = added.SnapshotID
	}
	return out, nil
}

// playlistID reads the id of a playlist from its link, its URI, or the id
// itself.
func playlistID(value string) (string, bool) {
	if id := strings.TrimSpace(value); spotifyID.MatchString(id) {
		return id, true
	}
	return idOf(value, "playlist")
}

// trackURI reads a song from its link or its URI, and returns its URI.
func trackURI(value string) (string, bool) {
	id, ok := idOf(value, "track")
	if !ok {
		return "", false
	}
	return "spotify:track:" + id, true
}

// idOf reads the id of a kind of item, "track" or "playlist", from
// spotify:<kind>:<id>, or from https://open.spotify.com/<kind>/<id>, with an
// optional language segment such as /intl-fr and any query.
func idOf(value, kind string) (string, bool) {
	value = strings.TrimSpace(value)
	if id, ok := strings.CutPrefix(value, "spotify:"+kind+":"); ok {
		return id, spotifyID.MatchString(id)
	}
	link, err := url.Parse(value)
	if err != nil || link.Scheme != "https" || link.Host != webHost {
		return "", false
	}
	segments := strings.Split(strings.Trim(link.Path, "/"), "/")
	if len(segments) == 3 && strings.HasPrefix(segments[0], "intl-") {
		segments = segments[1:]
	}
	if len(segments) != 2 || segments[0] != kind || !spotifyID.MatchString(segments[1]) {
		return "", false
	}
	return segments[1], true
}
