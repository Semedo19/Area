// Package secret holds sensitive values, such as passwords, keys and tokens,
// so that no log line, error message or JSON document can print them by
// accident. Only an explicit call to Reveal returns the value.
package secret

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
)

// Redacted is what every printed form of a Value shows instead of the value.
const Redacted = "[REDACTED]"

// Value is a sensitive string. The zero value holds an empty secret.
type Value struct {
	value string
}

// New wraps a sensitive string.
func New(value string) Value {
	return Value{value: value}
}

// Reveal returns the sensitive string. Call it only where the value is used,
// for example when opening a connection, never to log or display it.
func (v Value) Reveal() string {
	return v.value
}

// String hides the value from code that prints a fmt.Stringer.
func (Value) String() string {
	return Redacted
}

// Format hides the value from every fmt verb, including %#v and %d, which
// would otherwise print the struct field.
func (Value) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, Redacted)
}

// LogValue hides the value from log/slog, whatever the handler.
func (Value) LogValue() slog.Value {
	return slog.StringValue(Redacted)
}

// MarshalJSON hides the value from encoding/json, for example when a whole
// configuration struct is serialized.
func (Value) MarshalJSON() ([]byte, error) {
	return json.Marshal(Redacted)
}
