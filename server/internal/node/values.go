package node

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"time"
)

// canonicalOutputs checks the keys a node published against their
// declaration, and returns them in canonical form in a new map: the node's
// map is never changed. A nil value counts as absent and is left out. It
// describes a wrong value by its Go type, never by the value itself, which
// may be personal data.
func canonicalOutputs(decls []Output, out Values, prefix string) (Values, []string) {
	var issues []string
	for _, id := range slices.Sorted(maps.Keys(out)) {
		if !slices.ContainsFunc(decls, func(o Output) bool { return o.ID == id }) {
			issues = append(issues, fmt.Sprintf("%s.%s: not declared", prefix, id))
		}
	}
	published := Values{}
	for _, o := range decls {
		value, present := out[o.ID]
		if !present || value == nil {
			if !o.Optional {
				issues = append(issues, fmt.Sprintf("%s.%s: missing", prefix, o.ID))
			}
			continue
		}
		v, got := canonical(o.Type, value)
		if got != "" {
			issues = append(issues, fmt.Sprintf("%s.%s: want %s, got %s", prefix, o.ID, o.Type, got))
			continue
		}
		published[o.ID] = v
	}
	return published, issues
}

// canonical returns value in the Go type of typ. It also accepts the forms a
// node commonly builds: any integer or float32 for a number, a nil list or a
// []any of strings for a string_list. When value does not fit, it returns a
// description of what it got instead.
func canonical(typ Type, value any) (any, string) {
	switch typ {
	case TypeString:
		if s, ok := value.(string); ok {
			return s, ""
		}
	case TypeNumber:
		return canonicalNumber(value)
	case TypeBoolean:
		if b, ok := value.(bool); ok {
			return b, ""
		}
	case TypeDatetime:
		if t, ok := value.(time.Time); ok {
			if t.IsZero() {
				return nil, "the zero time"
			}
			return t, ""
		}
	case TypeStringList:
		return canonicalList(value)
	}
	return nil, fmt.Sprintf("%T", value)
}

func canonicalNumber(value any) (any, string) {
	var f float64
	switch v := value.(type) {
	case float64:
		f = v
	case float32:
		f = float64(v)
	case int:
		f = float64(v)
	case int32:
		f = float64(v)
	case int64:
		f = float64(v)
	case uint:
		f = float64(v)
	case uint32:
		f = float64(v)
	case uint64:
		f = float64(v)
	default:
		return nil, fmt.Sprintf("%T", value)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, "a non-finite number"
	}
	return f, ""
}

// canonicalList returns a non-nil []string: an empty list is a present
// value, encoded as [] in JSON, whereas null means missing (ADR 0009).
func canonicalList(value any) (any, string) {
	switch v := value.(type) {
	case []string:
		if v == nil {
			return []string{}, ""
		}
		return slices.Clone(v), ""
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Sprintf("a list holding a %T", item)
			}
			out = append(out, s)
		}
		return out, ""
	}
	return nil, fmt.Sprintf("%T", value)
}
