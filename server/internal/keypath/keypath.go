// Package keypath recognises key path references such as {{ trigger.title }}
// or {{ node_2.file_id }} in node parameters (ADR 0007).
//
// A reference names a node and one of the keys it publishes, one level deep,
// with optional spaces inside the braces. Nothing else is ever interpreted:
// no filter, no expression, no logic. Text that does not match is plain text.
package keypath

import "regexp"

const reference = `\{\{\s*[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\s*\}\}`

var (
	anyReference  = regexp.MustCompile(reference)
	loneReference = regexp.MustCompile(`^` + reference + `$`)
)

// Contains reports whether s holds at least one reference.
func Contains(s string) bool {
	return anyReference.MatchString(s)
}

// IsLone reports whether s is exactly one reference, with nothing around it.
// It is the only form accepted in a parameter that is not of type string.
func IsLone(s string) bool {
	return loneReference.MatchString(s)
}
