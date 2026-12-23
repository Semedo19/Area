package spotify

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"area/server/internal/node"
	"area/server/internal/outbound"
)

// refusals are the messages of the refusals of one call, which depend on
// what it asks.
type refusals struct {
	forbidden string // a 403
	notFound  string // a 404
}

// call sends one request to the API, with a JSON body when payload is not
// nil, and returns the response of a success: the caller closes its body.
// A failure is classified for Spotify, with the messages of refused.
func call(ctx context.Context, client *http.Client, method, url string, payload any, refused refusals) (*http.Response, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, node.Permanent(node.CodeInvalidParams, "cannot encode the request")
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, node.Permanent(node.CodeInvalidParams, "cannot build the request")
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if failure := outbound.Classify(resp, err); failure != nil {
		if resp != nil {
			defer func() { _ = resp.Body.Close() }()
		}
		return nil, spotifyFailure(resp, failure, refused)
	}
	return resp, nil
}

// maxErrorBytes bounds what is read of an error body: its reason only.
const maxErrorBytes = 4 << 10

// spotifyFailure adjusts the classification of outbound.Classify to Spotify.
// A 429 is either its rate limit, worth another try, or the quota of the
// app, which Spotify asks not to retry: its body then gives the reason
// QUOTA_EXCEEDED. A 403 and a 404 get the messages of refused.
func spotifyFailure(resp *http.Response, failure *node.Error, refused refusals) *node.Error {
	switch failure.Code {
	case node.CodeRateLimited:
		var answer struct {
			Error struct {
				Reason string `json:"reason"`
			} `json:"error"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, maxErrorBytes)).Decode(&answer) == nil &&
			answer.Error.Reason == "QUOTA_EXCEEDED" {
			return node.Permanent(node.CodeRateLimited, "the Spotify app has used up its quota: try again later")
		}
	case node.CodeForbidden:
		return node.Permanent(node.CodeForbidden, refused.forbidden)
	case node.CodeNotFound:
		return node.Permanent(node.CodeNotFound, refused.notFound)
	}
	return failure
}
