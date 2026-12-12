package connectors_test

import (
	"net/http"
	"slices"
	"testing"

	"area/server/internal/generated/connectorsapi"
)

// validateWorkflow checks a workflow against the catalogue for the API
// (ADR 0023): here, an AREA of the chat service of testRegistry.
var validateWorkflow = operation{"ValidateWorkflow", http.MethodPost, "/internal/workflows/validate",
	`{"trigger":{"type":"chat.mentioned","params":{}},` +
		`"reactions":[{"id":"node_1","type":"chat.post","params":{"outcome":"ok"}}],` +
		`"accepted_deprecated_types":[]}`}

// Past the checks of the caller, the API reaches validateWorkflow, which
// answers 500 until the workflow API implements it (#42).
func TestInternalAPILetsTheAPIReachValidateWorkflow(t *testing.T) {
	rec := call(t, validateWorkflow.method, validateWorkflow.path, "Bearer "+apiToken, validateWorkflow.body)

	wantError(t, rec, http.StatusInternalServerError, connectorsapi.InternalErrorCodeInternalError)
}

// WorkflowProblemCode is the part of ValidationErrorCode, in the public
// contract, that depends on the catalogue: the API returns these codes as
// they are, and a code outside it would break the public contract.
func TestWorkflowProblemCodesAreValidationErrorCodes(t *testing.T) {
	public := contractEnum(t, publicContract, "ValidationErrorCode")
	for _, code := range contractEnum(t, internalContract, "WorkflowProblemCode") {
		if !slices.Contains(public, code) {
			t.Errorf("WorkflowProblemCode %s is not a ValidationErrorCode of the public contract", code)
		}
	}
}
