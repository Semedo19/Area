package keypath_test

import (
	"testing"

	"area/server/internal/keypath"
)

func TestContains(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"plain text", "Hello", false},
		{"trigger reference", "{{ trigger.title }}", true},
		{"reference without spaces", "{{node_2.file_id}}", true},
		{"reference inside text", "New issue: {{ trigger.title }} ({{ trigger.url }})", true},
		{"unclosed braces", "{{ trigger.title", false},
		{"no key", "{{ trigger }}", false},
		{"nested key", "{{ trigger.author.login }}", false},
		{"uppercase", "{{ Trigger.Title }}", false},
		{"expression", "{{ trigger.number + 1 }}", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keypath.Contains(tt.in); got != tt.want {
				t.Errorf("Contains(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestIsLone(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"lone reference", "{{ trigger.number }}", true},
		{"lone reference without spaces", "{{node_3.id}}", true},
		{"text around", "#{{ trigger.number }}", false},
		{"two references", "{{ trigger.a }}{{ trigger.b }}", false},
		{"outer spaces", " {{ trigger.number }} ", false},
		{"plain text", "42", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keypath.IsLone(tt.in); got != tt.want {
				t.Errorf("IsLone(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
