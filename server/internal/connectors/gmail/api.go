package gmail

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
// classified for Gmail.
func get(ctx context.Context, client *http.Client, address string, out any) *node.Error {
	return call(ctx, client, http.MethodGet, address, nil, out)
}

// post sends payload in JSON to address, then does as get.
func post(ctx context.Context, client *http.Client, address string, payload, out any) *node.Error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return node.Permanent(node.CodeInvalidParams, "cannot encode the request to Gmail")
	}
	return call(ctx, client, http.MethodPost, address, encoded, out)
}

// call sends one request, with a JSON body unless body is nil, and decodes
// the JSON answer into out.
func call(ctx context.Context, client *http.Client, method, address string, body []byte, out any) *node.Error {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return node.Permanent(node.CodeInvalidParams, "cannot build the request to Gmail")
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
		return gmailFailure(resp, failure)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return outbound.DecodeFailure(err, "Gmail did not answer the expected JSON object")
	}
	return nil
}

// maxErrorBytes bounds what is read of an error body: its reasons only.
const maxErrorBytes = 16 << 10

// gmailFailure adjusts the classification of outbound.Classify to Gmail,
// which answers 403 both to a refusal and to a rate limit: the reasons of the
// body tell them apart. The limit of a minute is worth another try; the daily
// limit of the project is not. The message never quotes the body.
func gmailFailure(resp *http.Response, failure *node.Error) *node.Error {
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
			return node.Temporary(node.CodeRateLimited, "Gmail limits the calls of this account or of this server")
		case "dailyLimitExceeded":
			return node.Permanent(node.CodeRateLimited, "the Google project has used up its daily limit: try again later")
		}
	}
	return node.Permanent(node.CodeForbidden,
		"Gmail refused: link Gmail again and accept every permission; the Gmail API must also be enabled in the Google project (README)")
}
