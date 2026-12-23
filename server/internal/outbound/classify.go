package outbound

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"

	"area/server/internal/node"
)

// Classify turns the outcome of a call into the error a node type returns,
// following the shared table of ADR 0013. err is the error of Client.Do or of
// reading the body; resp is the response, when there is one. It returns nil
// for a call that succeeded: no error and a status below 400.
//
// A connector may override the result for its own service: GitHub signals
// its rate limit with a 403 that only its connector can tell from a refusal.
// A 401 is classified token_rejected; the connectors service catches it first
// to refresh the token once, when it can (ADR 0008).
//
// The message never quotes err nor the URL: a URL may hold a secret, such as
// a token in a query string.
func Classify(resp *http.Response, err error) *node.Error {
	if err != nil {
		return classifyError(err)
	}
	if resp == nil {
		return node.Permanent(node.CodeInvalidResponse, "the service gave no response")
	}
	return classifyStatus(resp.StatusCode)
}

func classifyError(err error) *node.Error {
	var netErr net.Error
	switch {
	case errors.Is(err, ErrResponseTooLarge):
		return node.Permanent(node.CodeInvalidResponse,
			fmt.Sprintf("the service answered more than %d bytes", MaxResponseBytes))
	case errors.Is(err, ErrRedirectRefused):
		return node.Permanent(node.CodeInvalidResponse, "the service redirected to another host, or too many times")
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return node.Temporary(node.CodeTimeout, "the service did not answer in time")
	case errors.Is(err, context.Canceled):
		return node.Temporary(node.CodeNetworkError, "the call was cancelled")
	default:
		return node.Temporary(node.CodeNetworkError, "the service could not be reached")
	}
}

func classifyStatus(status int) *node.Error {
	message := fmt.Sprintf("the service answered %d", status)
	switch {
	case status < http.StatusBadRequest:
		return nil
	case status == http.StatusRequestTimeout:
		// The service gave up waiting for our request: worth another try.
		return node.Temporary(node.CodeTimeout, message)
	case status == http.StatusTooManyRequests:
		return node.Temporary(node.CodeRateLimited, message)
	case status >= http.StatusInternalServerError:
		return node.Temporary(node.CodeServiceUnavailable, message)
	case status == http.StatusUnauthorized:
		return node.Permanent(node.CodeTokenRejected, message)
	case status == http.StatusForbidden:
		return node.Permanent(node.CodeForbidden, message)
	case status == http.StatusNotFound:
		return node.Permanent(node.CodeNotFound, message)
	default:
		return node.Permanent(node.CodeBadRequest, message)
	}
}

// DecodeFailure classifies err, the error of decoding the body of a success:
// a body that is not the JSON expected is a permanent failure described by
// what; a body cut by the network or by the size limit is classified as
// Classify does. An empty body ends at io.EOF before any value; a cut one,
// at io.ErrUnexpectedEOF.
func DecodeFailure(err error, what string) *node.Error {
	var syntax *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &typeErr) || errors.Is(err, io.EOF) {
		return node.Permanent(node.CodeInvalidResponse, what)
	}
	return Classify(nil, err)
}
