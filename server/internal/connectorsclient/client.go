// Package connectorsclient calls the internal API of the connectors service
// (ADR 0005), with the token of the calling service (ADR 0022). The API uses
// it; the scheduler and the worker will with their first operation (#48,
// #49).
package connectorsclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"area/server/internal/config"
	"area/server/internal/generated/connectorsapi"
)

// requestTimeout bounds a call to the connectors. It stays above the total
// timeout of a call to a third-party service (OUTBOUND_TIMEOUT, 15 s by
// default), which an operation may make on behalf of its caller.
const requestTimeout = 30 * time.Second

// ErrRefused marks an answer that a new try would not change: the connectors
// do not know the token of the caller (401), or the operation does not allow
// it (403, ADR 0022).
var ErrRefused = errors.New("refused")

// Client calls the internal API with the token of one calling service.
type Client struct {
	api *connectorsapi.ClientWithResponses
}

// New returns a client of the internal API at settings.URL, such as
// http://connectors:8080/internal, that presents settings.Token.
func New(settings config.ConnectorsClient) (*Client, error) {
	token := settings.Token
	api, err := connectorsapi.NewClientWithResponses(settings.URL,
		connectorsapi.WithHTTPClient(&http.Client{Timeout: requestTimeout}),
		connectorsapi.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set("Authorization", "Bearer "+token.Reveal())
			return nil
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("connectors client: %w", err)
	}
	return &Client{api: api}, nil
}

// Health checks that the connectors answer and accept the token of this
// caller.
func (c *Client) Health(ctx context.Context) error {
	response, err := c.api.GetHealthWithResponse(ctx)
	if err != nil {
		return fmt.Errorf("reach the connectors: %w", err)
	}
	if response.JSON200 == nil {
		return unexpected("health", response.StatusCode(), errorOf(response))
	}
	return nil
}

// errorOf returns the error of the contract that a refused call carries, if
// any.
func errorOf(response *connectorsapi.GetHealthResponse) *connectorsapi.InternalError {
	for _, body := range []*connectorsapi.InternalError{response.JSON401, response.JSON403, response.JSON500} {
		if body != nil {
			return body
		}
	}
	return nil
}

// unexpected describes an answer of the connectors other than the expected
// one, with the code of the contract when the body holds one. A 401 or a 403
// wraps ErrRefused.
func unexpected(operation string, status int, body *connectorsapi.InternalError) error {
	detail := fmt.Sprintf("HTTP %d", status)
	if body != nil {
		detail += " " + string(body.Code)
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return fmt.Errorf("connectors %s: %w: %s", operation, ErrRefused, detail)
	}
	return fmt.Errorf("connectors %s: %s", operation, detail)
}
