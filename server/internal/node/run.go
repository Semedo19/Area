package node

import (
	"context"
	"fmt"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Execute runs a REAction with the JSON-decoded params, after key path
// substitution: each value already has its declared JSON type, so a lone key
// path in a number parameter has become that number. Execute checks the
// params against the declaration and the node's own rules, calls the node,
// then checks that the published keys match the declaration (ADR 0009).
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
	if issues := checkOutputs(e.spec.Outputs, out, "outputs"); len(issues) > 0 {
		return nil, Permanent(CodeInvalidResponse, strings.Join(issues, "; "))
	}
	return out, nil
}

// Poll runs an Action with the trigger's JSON-decoded params, with the same
// checks as Execute. Every occurrence needs an id, a date and the declared
// keys: one bad occurrence fails the whole poll, so that none is silently
// lost.
func (r *Registry) Poll(ctx context.Context, typeID string, params map[string]any, since time.Time, client *http.Client) ([]Occurrence, error) {
	e, ok := r.find(KindAction, typeID)
	if !ok {
		return nil, Permanent(CodeUnknownNodeType, fmt.Sprintf("no action %q", typeID))
	}
	known, err := e.resolve(params)
	if err != nil {
		return nil, err
	}
	found, err := e.action.Poll(ctx, PollInput{Params: known, Since: since, HTTP: client})
	if err != nil {
		return nil, fmt.Errorf("action %s: %w", typeID, err)
	}
	var issues []string
	for i, occ := range found {
		prefix := fmt.Sprintf("occurrences[%d]", i)
		if occ.ID == "" {
			issues = append(issues, prefix+".id: empty")
		}
		if occ.At.IsZero() {
			issues = append(issues, prefix+".at: zero")
		}
		issues = append(issues, checkOutputs(e.spec.Outputs, occ.Outputs, prefix+".outputs")...)
	}
	if len(issues) > 0 {
		return nil, Permanent(CodeInvalidResponse, strings.Join(issues, "; "))
	}
	return found, nil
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

// checkOutputs lists how out differs from the declared keys. It names the
// Go type of a wrong value, never the value itself, which may be personal
// data.
func checkOutputs(decls []Output, out Values, prefix string) []string {
	var issues []string
	for _, id := range slices.Sorted(maps.Keys(out)) {
		if !slices.ContainsFunc(decls, func(o Output) bool { return o.ID == id }) {
			issues = append(issues, fmt.Sprintf("%s.%s: not declared", prefix, id))
		}
	}
	for _, o := range decls {
		value, present := out[o.ID]
		if !present || value == nil {
			if !o.Optional {
				issues = append(issues, fmt.Sprintf("%s.%s: missing", prefix, o.ID))
			}
			continue
		}
		if got := mismatch(o.Type, value); got != "" {
			issues = append(issues, fmt.Sprintf("%s.%s: want %s, got %s", prefix, o.ID, o.Type, got))
		}
	}
	return issues
}

// mismatch describes value if it is not a valid Go value of typ, and returns
// "" otherwise.
func mismatch(typ Type, value any) string {
	ok := false
	switch v := value.(type) {
	case string:
		ok = typ == TypeString
	case float64:
		if typ == TypeNumber && (math.IsNaN(v) || math.IsInf(v, 0)) {
			return "a non-finite number"
		}
		ok = typ == TypeNumber
	case bool:
		ok = typ == TypeBoolean
	case time.Time:
		if typ == TypeDatetime && v.IsZero() {
			return "the zero time"
		}
		ok = typ == TypeDatetime
	case []string:
		ok = typ == TypeStringList
	}
	if ok {
		return ""
	}
	return fmt.Sprintf("%T", value)
}
