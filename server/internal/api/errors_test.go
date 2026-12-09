package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"area/server/internal/generated/publicapi"
	"area/server/internal/logging"
)

func TestInvalidRequestMessageNamesTheParameterOnly(t *testing.T) {
	decoding := errors.New("error unmarshaling 'secret-value' text")
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"format", &publicapi.InvalidParamFormatError{ParamName: "workflow_id", Err: decoding}, "invalid parameter workflow_id"},
		{"unmarshaling", &publicapi.UnmarshalingParamError{ParamName: "limit", Err: decoding}, "invalid parameter limit"},
		{"too many values", &publicapi.TooManyValuesForParamError{ParamName: "status", Count: 2}, "invalid parameter status"},
		{"unescaped cookie", &publicapi.UnescapedCookieParamError{ParamName: "area_session", Err: decoding}, "invalid parameter area_session"},
		{"required parameter", &publicapi.RequiredParamError{ParamName: "state"}, "missing parameter state"},
		{"required header", &publicapi.RequiredHeaderError{ParamName: "Origin", Err: decoding}, "missing header Origin"},
		{"body", decoding, "invalid request body"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := invalidRequestMessage(tt.err)

			if got != tt.want {
				t.Fatalf("message = %q, want %q", got, tt.want)
			}
			if strings.Contains(got, "secret-value") {
				t.Fatalf("message quotes the value sent: %q", got)
			}
		})
	}
}

func TestInternalErrorIsLoggedButNeverReturned(t *testing.T) {
	var logs bytes.Buffer
	handler := internalError(logging.New(&logs, slog.LevelInfo))
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/me", nil)

	handler(recorder, request, errors.New("query failed: connection refused"))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	var body publicapi.ApiError
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not an ApiError: %q: %v", recorder.Body.String(), err)
	}
	if body.Code != publicapi.ApiErrorCodeInternalError || strings.Contains(recorder.Body.String(), "connection refused") {
		t.Fatalf("answer = %q, want internal_error without the error text", recorder.Body.String())
	}
	if !strings.Contains(logs.String(), "connection refused") || !strings.Contains(logs.String(), `"level":"ERROR"`) {
		t.Fatalf("error not logged: %q", logs.String())
	}
}
