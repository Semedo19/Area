package node

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"area/server/internal/keypath"
)

// Scope holds what the nodes already run in a run published, by their id in
// the workflow: "trigger", "node_2". The worker builds it from the results of
// Poll and Execute, and keeps in it only the nodes visible from the node it
// substitutes (ADR 0007): the trigger, then the reactions before that node
// on its path. Substitute checks that a referenced node ran, not that it is
// visible.
type Scope map[string]Published

// Published is what one node of the run published.
type Published struct {
	Type   string // node type id in the current definition, e.g. "github.issue_opened"
	Values Values // as Poll or Execute returned them, in canonical form

	// Outdated is set when Values may follow an older declaration than the
	// current one, as on a replay (ADR 0013): the node was modified since it
	// ran, or its node type has published a new key since (ADR 0012). A key
	// of the current declaration that is absent from Values, or of another
	// type, then counts as missing instead of failing the node. The worker
	// decides how it detects such values.
	Outdated bool
}

// Substitute replaces the key paths in the JSON-decoded params of a REAction
// with the values of scope, just before Execute (ADR 0009). It returns new
// params, ready for Execute, and the key paths found missing, sorted and
// listed once, for the run to record. params is never changed.
//   - In a string parameter, each key path becomes the text of its value, in
//     the fixed format of ADR 0009, or an empty string when it is missing.
//   - In a parameter of another type, a lone key path becomes its value, in
//     the JSON form Execute reads. A missing value fails the node with
//     missing_value, even when the parameter is optional.
//   - Everything else is copied as is: literal values, braces inside a list,
//     parameters that are not declared, which Execute then refuses.
//
// Each text is read once: a value that holds "{{ … }}" is copied, never read
// again as a key path. Nothing is evaluated.
//
// Before its value is read, a key path is checked against the declarations:
// its node ran, its node type declares the key, with the type of the
// parameter for a lone key path, and only an optional key may be missing,
// except in the values of an Outdated node. The workflow is checked against
// the same rules when saved; here, breaking one fails the node with
// invalid_params instead of passing an unknown key off as missing. Both
// failures are permanent *Error values whose message names parameters and
// key paths, never a value.
func (r *Registry) Substitute(typeID string, params map[string]any, scope Scope) (map[string]any, []string, error) {
	e, ok := r.find(KindReaction, typeID)
	if !ok {
		return nil, nil, Permanent(CodeUnknownNodeType, fmt.Sprintf("no reaction %q", typeID))
	}
	s := substitution{registry: r, scope: scope, missing: []string{}}
	out := make(map[string]any, len(params))
	for _, id := range slices.Sorted(maps.Keys(params)) {
		out[id] = params[id]
		if i := slices.IndexFunc(e.spec.Params, func(p Param) bool { return p.ID == id }); i >= 0 {
			out[id] = s.param(e.spec.Params[i], params[id])
		}
	}
	if len(s.invalid) > 0 {
		return nil, nil, Permanent(CodeInvalidParams, strings.Join(s.invalid, "; "))
	}
	if len(s.failed) > 0 {
		return nil, nil, Permanent(CodeMissingValue, strings.Join(s.failed, "; "))
	}
	slices.Sort(s.missing)
	return out, slices.Compact(s.missing), nil
}

// substitution collects what Substitute finds, parameter after parameter.
type substitution struct {
	registry *Registry
	scope    Scope
	missing  []string // key paths emptied in a string parameter
	failed   []string // parameters of another type whose key path is missing
	invalid  []string // key paths that break the declarations
}

func (s *substitution) param(p Param, value any) any {
	str, ok := value.(string)
	if !ok {
		return value
	}
	if p.Type == TypeString {
		return keypath.Replace(str, func(ref keypath.Ref) string { return s.inText(p, ref) })
	}
	if ref, lone := keypath.Lone(str); lone {
		return s.lone(p, ref)
	}
	return value
}

// inText returns what replaces ref inside a string parameter.
func (s *substitution) inText(p Param, ref keypath.Ref) string {
	_, value, ok := s.lookup("params."+p.ID, ref)
	if !ok {
		return ""
	}
	if value == nil {
		s.missing = append(s.missing, ref.String())
		return ""
	}
	return textOf(value)
}

// lone returns what replaces a parameter of another type made of ref alone.
func (s *substitution) lone(p Param, ref keypath.Ref) any {
	decl, value, ok := s.lookup("params."+p.ID, ref)
	switch {
	case !ok:
		return nil
	case decl.Type != p.Type:
		s.invalid = append(s.invalid, fmt.Sprintf("params.%s: %s is a %s, want %s", p.ID, ref, decl.Type, p.Type))
		return nil
	case value == nil:
		s.failed = append(s.failed, fmt.Sprintf("params.%s: %s", p.ID, ref))
		return nil
	}
	return jsonValue(value)
}

// lookup returns the declaration of the key ref names, and its value in
// canonical form, nil when it is missing. ok is false when ref breaks the
// declarations: the problem is then recorded, prefixed with where, the
// parameter that holds ref.
func (s *substitution) lookup(where string, ref keypath.Ref) (decl Output, value any, ok bool) {
	fail := func(format string, args ...any) (Output, any, bool) {
		prefix := fmt.Sprintf("%s: %s: ", where, ref)
		s.invalid = append(s.invalid, prefix+fmt.Sprintf(format, args...))
		return Output{}, nil, false
	}
	published, ran := s.scope[ref.Node]
	if !ran {
		return fail("no such node in this run")
	}
	e, known := s.registry.entries[published.Type]
	if !known {
		return fail("unknown node type %q", published.Type)
	}
	i := slices.IndexFunc(e.spec.Outputs, func(o Output) bool { return o.ID == ref.Key })
	if i < 0 {
		return fail("not published by %s", published.Type)
	}
	decl = e.spec.Outputs[i]
	raw, present := published.Values[ref.Key]
	if !present || raw == nil {
		if !decl.Optional && !published.Outdated {
			return fail("required key missing")
		}
		return decl, nil, true
	}
	value, got := canonical(decl.Type, raw)
	switch {
	case got != "" && published.Outdated:
		return decl, nil, true
	case got != "":
		return fail("want %s, got %s", decl.Type, got)
	}
	return decl, value, true
}

// textOf writes a value in canonical form in the fixed format of ADR 0009,
// the same for every user whatever their language or time zone: a number in
// decimal notation without useless zeros, a datetime in RFC 3339 in UTC to
// the second, a list joined by ", ".
func textOf(value any) string {
	switch v := value.(type) {
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	case time.Time:
		return v.UTC().Format(time.RFC3339)
	case []string:
		return strings.Join(v, ", ")
	default:
		s, _ := value.(string)
		return s
	}
}

// jsonValue returns a value in canonical form as encoding/json decodes it,
// the form Execute reads. A datetime keeps its fraction of a second: it is a
// value here, not a text shown to the user.
func jsonValue(value any) any {
	switch v := value.(type) {
	case time.Time:
		return v.Format(time.RFC3339Nano)
	case []string:
		items := make([]any, len(v))
		for i, item := range v {
			items[i] = item
		}
		return items
	default:
		return value
	}
}
