package node

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Execute runs a REAction with the JSON-decoded params, after key path
// substitution: each value already has its declared JSON type, so a lone key
// path in a number parameter has become that number. A non-text parameter
// whose key path is missing never reaches Execute: the substitution fails
// the node with missing_value (ADR 0009). Here a null optional parameter is
// simply absent.
//
// Execute checks the params against the declaration and the node's own
// rules, calls the node, then checks the published keys against the
// declaration (ADR 0009) and returns them in canonical form.
//
// The registry's own errors are permanent *Error values. The node's errors
// are returned wrapped, for the caller to classify (ADR 0013): one that is
// not a *Error may quote a URL holding a secret, such as a Discord webhook,
// so the caller never forwards nor logs its text.
func (r *Registry) Execute(ctx context.Context, typeID string, params map[string]any, client *http.Client) (Values, error) {
	e, ok := r.find(KindReaction, typeID)
	if !ok {
		return nil, Permanent(CodeUnknownNodeType, fmt.Sprintf("no reaction %q", typeID))
	}
	known, err := e.resolve(params)
	if err != nil {
		return nil, err
	}
	out, err := e.reaction.Execute(ctx, ExecInput{Params: known, HTTP: client})
	if err != nil {
		return nil, fmt.Errorf("reaction %s: %w", typeID, err)
	}
	published, issues := canonicalOutputs(e.spec.Outputs, out, "outputs")
	if len(issues) > 0 {
		return nil, Permanent(CodeInvalidResponse, strings.Join(issues, "; "))
	}
	return published, nil
}

// PollResult is what Registry.Poll found.
type PollResult struct {
	Occurrences []Occurrence // the valid ones, with their keys in canonical form
	Rejected    []Rejection  // the ones that do not match the declaration
}

// Rejection is an occurrence that Poll left out. Reason names what is wrong,
// never a value: the caller can log it as is.
type Rejection struct {
	Index  int    // position in the node's answer
	ID     string // empty when the id itself is missing
	Reason string
}

// Poll runs an Action with the trigger's JSON-decoded params, with the same
// checks as Execute. An occurrence without an id, without a date, or whose
// keys do not match the declaration is left out and listed in Rejected: such
// an answer is a permanent failure (ADR 0009, ADR 0013), so retrying would
// repeat it, and it must not hold back the valid occurrences of the same
// poll. The caller logs the rejections.
func (r *Registry) Poll(ctx context.Context, typeID string, params map[string]any, since time.Time, client *http.Client) (PollResult, error) {
	e, ok := r.find(KindAction, typeID)
	if !ok {
		return PollResult{}, Permanent(CodeUnknownNodeType, fmt.Sprintf("no action %q", typeID))
	}
	known, err := e.resolve(params)
	if err != nil {
		return PollResult{}, err
	}
	found, err := e.action.Poll(ctx, PollInput{Params: known, Since: since, HTTP: client})
	if err != nil {
		return PollResult{}, fmt.Errorf("action %s: %w", typeID, err)
	}
	return sortOccurrences(e.spec.Outputs, found), nil
}

// sortOccurrences separates the valid occurrences from the others.
func sortOccurrences(decls []Output, found []Occurrence) PollResult {
	result := PollResult{Occurrences: []Occurrence{}, Rejected: []Rejection{}}
	for i, occ := range found {
		var issues []string
		if occ.ID == "" {
			issues = append(issues, "id: empty")
		}
		if occ.At.IsZero() {
			issues = append(issues, "at: zero")
		}
		outputs, outputIssues := canonicalOutputs(decls, occ.Outputs, "outputs")
		issues = append(issues, outputIssues...)
		if len(issues) > 0 {
			result.Rejected = append(result.Rejected, Rejection{Index: i, ID: occ.ID, Reason: strings.Join(issues, "; ")})
			continue
		}
		result.Occurrences = append(result.Occurrences, Occurrence{ID: occ.ID, At: occ.At, Outputs: outputs})
	}
	return result
}

// resolve decodes the params at run time and applies the node's own rules.
func (e entry) resolve(params map[string]any) (Values, error) {
	known, problems := decodeParams(e.spec.Params, params, false)
	problems = append(problems, nodeProblems(e.node(), known)...)
	if len(problems) == 0 {
		return known, nil
	}
	parts := make([]string, len(problems))
	for i, p := range problems {
		parts[i] = p.Path + ": " + p.Code
		if reason := p.Args["reason"]; reason != "" {
			parts[i] += " (" + reason + ")"
		}
		if typ := p.Args["type"]; typ != "" {
			parts[i] += " (want " + typ + ")"
		}
	}
	return nil, Permanent(CodeInvalidParams, strings.Join(parts, "; "))
}
