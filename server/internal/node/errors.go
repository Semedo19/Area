package node

// Codes of the problems returned by ValidateParams (ADR 0007). Clients
// translate them.
const (
	CodeUnknownNodeType   = "unknown_node_type"
	CodeUnknownParam      = "unknown_param"
	CodeMissingParam      = "missing_param"
	CodeParamTypeMismatch = "param_type_mismatch"
	CodeInvalidParamValue = "invalid_param_value"
)

// Codes of the errors returned by Substitute, Execute and Poll before or
// after calling a node. All are permanent: the same input gives the same
// result (ADR 0009, ADR 0013).
const (
	CodeInvalidParams   = "invalid_params"
	CodeInvalidResponse = "invalid_response"
	CodeMissingValue    = "missing_value"
)

// Codes of the errors a call to a service can give, from the shared table of
// ADR 0013 (docs/architecture/failure-semantics.md). outbound.Classify picks
// one from the answer; a connector may pick another for its own service.
const (
	CodeServiceUnavailable = "service_unavailable"
	CodeRateLimited        = "rate_limited"
	CodeNetworkError       = "network_error"
	CodeTimeout            = "timeout"
	CodeBadRequest         = "bad_request"
	CodeForbidden          = "forbidden"
	CodeNotFound           = "not_found"
	CodeTokenRejected      = "token_rejected"
)

// Problem is one error found when a workflow is saved, in the format of
// ADR 0007. Path is relative to the node, e.g. "params.repo": the caller
// prefixes it with the node id.
type Problem struct {
	Code string
	Path string
	Args map[string]string
}

// Error is a failure of a node at run time, classified as ADR 0013 requires.
// Message is shown as a detail: it never holds a token nor a secret.
type Error struct {
	Code      string
	Message   string
	Retryable bool
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Temporary returns an error worth retrying later: service down, rate
// limited, network failure, timeout.
func Temporary(code, message string) *Error {
	return &Error{Code: code, Message: message, Retryable: true}
}

// Permanent returns an error that a retry would repeat.
func Permanent(code, message string) *Error {
	return &Error{Code: code, Message: message}
}
