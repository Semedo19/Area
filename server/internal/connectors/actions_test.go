package connectors_test

import (
	"net/http"
	"testing"

	"area/server/internal/generated/connectorsapi"
)

// pollAction polls an Action for the scheduler (ADR 0010).
var pollAction = operation{"PollAction", http.MethodPost, "/internal/actions/poll",
	`{"watch_id":"00000000-0000-0000-0000-00000000000b","user_id":"00000000-0000-0000-0000-000000000001",` +
		`"node_type":"chat.mentioned","params":{},"since":"2026-12-14T00:00:00Z"}`}

// Past the checks of the caller, the scheduler reaches pollAction, which
// answers 500 until the connectors implement it (#230).
func TestInternalAPILetsTheSchedulerReachPollAction(t *testing.T) {
	rec := call(t, pollAction.method, pollAction.path, "Bearer "+schedulerToken, pollAction.body)

	wantError(t, rec, http.StatusInternalServerError, connectorsapi.InternalErrorCodeInternalError)
}

func TestPollActionIsForTheSchedulerOnly(t *testing.T) {
	for caller, token := range map[string]string{"api": apiToken, "worker": workerToken} {
		t.Run(caller, func(t *testing.T) {
			rec := call(t, pollAction.method, pollAction.path, "Bearer "+token, pollAction.body)

			wantError(t, rec, http.StatusForbidden, connectorsapi.InternalErrorCodeCallerNotAllowed)
		})
	}
}
