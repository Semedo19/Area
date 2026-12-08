package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"area/server/internal/generated/publicapi"
)

// writeAPIError answers with an ApiError, the error format of the contract.
// The generated code would otherwise answer in plain text.
func writeAPIError(w http.ResponseWriter, status int, code publicapi.ApiErrorCode, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(publicapi.ApiError{Code: code, Message: message})
}

// invalidRequest handles a request that the generated code cannot read: a
// path or query parameter of the wrong format, or a body that is not the
// JSON of the contract (400 invalid_request).
//
// The message names the parameter at fault, never its value nor the text of
// the decoding error, which quotes the value.
func invalidRequest(w http.ResponseWriter, _ *http.Request, err error) {
	writeAPIError(w, http.StatusBadRequest, publicapi.ApiErrorCodeInvalidRequest, invalidRequestMessage(err))
}

func invalidRequestMessage(err error) string {
	var (
		format   *publicapi.InvalidParamFormatError
		required *publicapi.RequiredParamError
		decoding *publicapi.UnmarshalingParamError
		tooMany  *publicapi.TooManyValuesForParamError
		header   *publicapi.RequiredHeaderError
		cookie   *publicapi.UnescapedCookieParamError
	)
	switch {
	case errors.As(err, &format):
		return "invalid parameter " + format.ParamName
	case errors.As(err, &decoding):
		return "invalid parameter " + decoding.ParamName
	case errors.As(err, &tooMany):
		return "invalid parameter " + tooMany.ParamName
	case errors.As(err, &cookie):
		return "invalid parameter " + cookie.ParamName
	case errors.As(err, &required):
		return "missing parameter " + required.ParamName
	case errors.As(err, &header):
		return "missing header " + header.ParamName
	default:
		return "invalid request body"
	}
}

// internalError handles an error returned by an operation: it is logged, and
// the client only gets internal_error, never its text (ADR 0015).
func internalError(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		logger.ErrorContext(r.Context(), "operation failed",
			slog.String("route", r.Pattern),
			slog.Any("error", err),
		)
		writeAPIError(w, http.StatusInternalServerError, publicapi.ApiErrorCodeInternalError, "internal error")
	}
}
