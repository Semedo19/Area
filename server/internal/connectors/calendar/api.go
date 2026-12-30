package calendar

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"area/server/internal/node"
	"area/server/internal/outbound"
)

// get reads address and decodes its JSON answer into out. A failure is
// classified for Google Calendar.
func get(ctx context.Context, client *http.Client, address string, out any) *node.Error {
	return call(ctx, client, http.MethodGet, address, nil, out)
}

// post sends payload in JSON to address, then does as get.
func post(ctx context.Context, client *http.Client, address string, payload, out any) *node.Error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return node.Permanent(node.CodeInvalidParams, "cannot encode the request to Google Calendar")
	}
	return call(ctx, client, http.MethodPost, address, encoded, out)
}

// call sends one request, with a JSON body unless body is nil, and decodes
// the JSON answer into out.
func call(ctx context.Context, client *http.Client, method, address string, body []byte, out any) *node.Error {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return node.Permanent(node.CodeInvalidParams, "cannot build the request to Google Calendar")
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if resp != nil {
		defer func() { _ = resp.Body.Close() }()
	}
	if failure := outbound.Classify(resp, err); failure != nil {
		return calendarFailure(resp, failure)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return outbound.DecodeFailure(err, "Google Calendar did not answer the expected JSON object")
	}
	return nil
}

// maxErrorBytes bounds what is read of an error body: its reasons only.
const maxErrorBytes = 16 << 10

// calendarFailure adjusts the classification of outbound.Classify to Google
// Calendar, which answers 403 both to a refusal and to a rate limit: the
// reasons of the body tell them apart. The limit of a minute is worth another
// try; the usage limit of the account, which Google lifts later, is not. The
// message never quotes the body.
func calendarFailure(resp *http.Response, failure *node.Error) *node.Error {
	if failure.Code == node.CodeNotFound {
		return node.Permanent(node.CodeNotFound, "calendar not found: only the calendars you own can be used")
	}
	if failure.Code != node.CodeForbidden {
		return failure
	}
	var answer struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	// A body that cannot be read gives no reason: the refusal stays.
	_ = json.NewDecoder(io.LimitReader(resp.Body, maxErrorBytes)).Decode(&answer)
	for _, e := range answer.Error.Errors {
		switch e.Reason {
		case "rateLimitExceeded", "userRateLimitExceeded":
			return node.Temporary(node.CodeRateLimited, "Google Calendar limits the calls of this account or of this server")
		case "quotaExceeded":
			return node.Permanent(node.CodeRateLimited, "this account has used up its Google Calendar limits: try again later")
		}
	}
	return node.Permanent(node.CodeForbidden,
		"Google Calendar refused: the calendar must be yours; the Google Calendar API must also be enabled in the Google project (README)")
}
