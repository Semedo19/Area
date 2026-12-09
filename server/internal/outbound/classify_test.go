package outbound_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"area/server/internal/node"
	"area/server/internal/outbound"
)

func TestClassifyStatus(t *testing.T) {
	tests := []struct {
		status    int
		code      string // empty for a success
		retryable bool
	}{
		{http.StatusOK, "", false},
		{http.StatusCreated, "", false},
		{http.StatusNoContent, "", false},
		{http.StatusNotModified, "", false},
		{http.StatusBadRequest, node.CodeBadRequest, false},
		{http.StatusUnauthorized, node.CodeTokenRejected, false},
		{http.StatusForbidden, node.CodeForbidden, false},
		{http.StatusNotFound, node.CodeNotFound, false},
		{http.StatusRequestTimeout, node.CodeTimeout, true},
		{http.StatusConflict, node.CodeBadRequest, false},
		{http.StatusUnprocessableEntity, node.CodeBadRequest, false},
		{http.StatusTooManyRequests, node.CodeRateLimited, true},
		{http.StatusInternalServerError, node.CodeServiceUnavailable, true},
		{http.StatusBadGateway, node.CodeServiceUnavailable, true},
		{http.StatusServiceUnavailable, node.CodeServiceUnavailable, true},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.status), func(t *testing.T) {
			got := outbound.Classify(&http.Response{StatusCode: tt.status}, nil)

			if tt.code == "" {
				if got != nil {
					t.Fatalf("Classify() = %+v, want nil", got)
				}
				return
			}
			assertCode(t, got, tt.code, tt.retryable)
		})
	}
}

func TestClassifyError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code string
	}{
		{"deadline", fmt.Errorf("call: %w", context.DeadlineExceeded), node.CodeTimeout},
		{"cancelled", fmt.Errorf("call: %w", context.Canceled), node.CodeNetworkError},
		{"other", errors.New("connection reset by peer"), node.CodeNetworkError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertCode(t, outbound.Classify(nil, tt.err), tt.code, true)
		})
	}
}

func TestClassifyWithoutResponse(t *testing.T) {
	assertCode(t, outbound.Classify(nil, nil), node.CodeInvalidResponse, false)
}

func TestUnreachableServiceIsANetworkErrorWithoutTheURL(t *testing.T) {
	// A closed server refuses the connection.
	server := httptest.NewServer(http.NotFoundHandler())
	url := server.URL + "/hook?token=s3cret-value"
	server.Close()

	_, got := get(t, url)

	assertCode(t, got, node.CodeNetworkError, true)
	if strings.Contains(got.Message, "s3cret") || strings.Contains(got.Message, server.URL) {
		t.Fatalf("message %q quotes the URL", got.Message)
	}
}
