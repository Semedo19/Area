// Package keypath recognises key path references such as {{ trigger.title }}
// or {{ node_2.file_id }} in node parameters (ADR 0007), and replaces them.
//
// A reference names a node and one of the keys it publishes, one level deep,
// with optional spaces inside the braces. Nothing else is ever interpreted:
// no filter, no expression, no logic. Text that does not match is plain text.
package keypath

import (
	"regexp"
	"strings"
)

const reference = `\{\{\s*([a-z][a-z0-9_]*)\.([a-z][a-z0-9_]*)\s*\}\}`

var (
	anyReference  = regexp.MustCompile(reference)
	loneReference = regexp.MustCompile(`^` + reference + `$`)
)

// Ref is a reference to a key published by a node.
type Ref struct {
	Node string // "trigger" or "node_N"
	Key  string
}

// String returns the reference as the run records it, e.g. "trigger.title".
func (r Ref) String() string { return r.Node + "." + r.Key }

// Contains reports whether s holds at least one reference.
func Contains(s string) bool {
	return anyReference.MatchString(s)
}

// IsLone reports whether s is exactly one reference, with nothing around it.
// It is the only form accepted in a parameter that is not of type string.
func IsLone(s string) bool {
	return loneReference.MatchString(s)
}

// Lone returns the reference s is made of, when s is exactly one reference.
func Lone(s string) (Ref, bool) {
	m := loneReference.FindStringSubmatch(s)
	if m == nil {
		return Ref{}, false
	}
	return Ref{Node: m[1], Key: m[2]}, true
}

// All returns the references s holds, from left to right, a repeated one as
// many times as it appears.
func All(s string) []Ref {
	var refs []Ref
	for _, m := range anyReference.FindAllStringSubmatch(s, -1) {
		refs = append(refs, Ref{Node: m[1], Key: m[2]})
	}
	return refs
}

// Replace returns s with each reference replaced by what replace returns for
// it. It reads s once, from left to right, and copies the text between
// references as is. The text replace returns is never read again: a value
// that holds "{{ … }}" stays plain text (ADR 0009).
func Replace(s string, replace func(Ref) string) string {
	var b strings.Builder
	last := 0
	for _, m := range anyReference.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(s[last:m[0]])
		b.WriteString(replace(Ref{Node: s[m[2]:m[3]], Key: s[m[4]:m[5]]}))
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}
