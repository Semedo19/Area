package node

import (
	"maps"
	"slices"
	"time"

	"area/server/internal/keypath"
)

// ValidateParams checks the parameters of a node when a workflow is saved
// (ADR 0007), and returns every problem found. params is the JSON-decoded
// object of the node. It checks, in order:
//   - the node type exists with this kind;
//   - every parameter is declared;
//   - every required parameter is present and not empty: null, "" and []
//     count as absent;
//   - every literal value has its declared type;
//   - the node's own rules (Node.Validate), on the literal values.
//
// A value holding a key path is skipped: text with key paths in a string
// parameter, or a lone key path in any other one. Braces inside the items of
// a literal list are plain text (ADR 0007). Whether the reference exists and
// has the right type is checked with the workflow's other nodes, outside
// this package. So is a deprecated node type (Spec.Deprecated), which is
// refused only if the stored workflow did not already use it (ADR 0012).
func (r *Registry) ValidateParams(kind Kind, typeID string, params map[string]any) []Problem {
	e, ok := r.find(kind, typeID)
	if !ok {
		return []Problem{{Code: CodeUnknownNodeType, Path: "type"}}
	}
	known, problems := decodeParams(e.spec.Params, params, true)
	return append(problems, nodeProblems(e.node(), known)...)
}

func (e entry) node() Node {
	if e.kind == KindAction {
		return e.action
	}
	return e.reaction
}

// decodeParams converts the JSON-decoded params into Values of their
// declared types. When a workflow is saved, empty values count as absent and
// values holding a key path are left out. At run time, values are final: a
// text emptied by a missing key path is present (ADR 0009), and braces are
// plain text.
func decodeParams(decls []Param, params map[string]any, atSave bool) (Values, []Problem) {
	var problems []Problem
	for _, id := range slices.Sorted(maps.Keys(params)) {
		if !slices.ContainsFunc(decls, func(p Param) bool { return p.ID == id }) {
			problems = append(problems, Problem{Code: CodeUnknownParam, Path: "params." + id})
		}
	}
	known := Values{}
	for _, p := range decls {
		path := "params." + p.ID
		value, present := params[p.ID]
		if !present || value == nil || (atSave && isEmpty(value)) {
			if p.Required {
				problems = append(problems, Problem{Code: CodeMissingParam, Path: path})
			}
			continue
		}
		if atSave && holdsKeyPath(p.Type, value) {
			continue
		}
		typed, ok := decodeValue(p.Type, value)
		if !ok {
			problems = append(problems, Problem{Code: CodeParamTypeMismatch, Path: path,
				Args: map[string]string{"type": string(p.Type)}})
			continue
		}
		known[p.ID] = typed
	}
	return known, problems
}

func nodeProblems(n Node, known Values) []Problem {
	var problems []Problem
	for _, pe := range n.Validate(known) {
		problems = append(problems, Problem{Code: CodeInvalidParamValue, Path: "params." + pe.Param,
			Args: map[string]string{"reason": pe.Reason}})
	}
	return problems
}

func isEmpty(value any) bool {
	switch v := value.(type) {
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	}
	return false
}

func holdsKeyPath(typ Type, value any) bool {
	s, ok := value.(string)
	if !ok {
		return false
	}
	if typ == TypeString {
		return keypath.Contains(s)
	}
	return keypath.IsLone(s)
}

// decodeValue converts a value decoded by encoding/json into the Go type of
// typ.
func decodeValue(typ Type, value any) (any, bool) {
	switch typ {
	case TypeString:
		s, ok := value.(string)
		return s, ok
	case TypeNumber:
		f, ok := value.(float64) // JSON never decodes to NaN nor an infinity
		return f, ok
	case TypeBoolean:
		b, ok := value.(bool)
		return b, ok
	case TypeDatetime:
		s, ok := value.(string)
		if !ok {
			return nil, false
		}
		t, err := time.Parse(time.RFC3339, s)
		return t, err == nil && !t.IsZero()
	case TypeStringList:
		return decodeStringList(value)
	}
	return nil, false
}

func decodeStringList(value any) (any, bool) {
	items, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}
