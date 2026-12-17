package keypath_test

import (
	"slices"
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

func TestLone(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		want   keypath.Ref
		wantOK bool
	}{
		{"trigger key", "{{ trigger.number }}", keypath.Ref{Node: "trigger", Key: "number"}, true},
		{"node key without spaces", "{{node_3.file_id}}", keypath.Ref{Node: "node_3", Key: "file_id"}, true},
		{"text around", "#{{ trigger.number }}", keypath.Ref{}, false},
		{"plain text", "42", keypath.Ref{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := keypath.Lone(tt.in)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("Lone(%q) = %+v, %v; want %+v, %v", tt.in, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestAll(t *testing.T) {
	title := keypath.Ref{Node: "trigger", Key: "title"}
	url := keypath.Ref{Node: "node_1", Key: "url"}
	tests := []struct {
		name string
		in   string
		want []keypath.Ref
	}{
		{"plain text", "Hello", nil},
		{"references inside text, from left to right", "{{ node_1.url }}: {{trigger.title}}", []keypath.Ref{url, title}},
		{"same reference twice", "{{ trigger.title }}/{{ trigger.title }}", []keypath.Ref{title, title}},
		{"not references", "{{ trigger }} {{ Trigger.title }} {{ trigger.author.login }} {{ trigger.number + 1 }}", nil},
		{"reference inside extra braces", "{{{{ trigger.title }}}}", []keypath.Ref{title}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keypath.All(tt.in); !slices.Equal(got, tt.want) {
				t.Errorf("All(%q) = %+v, want %+v", tt.in, got, tt.want)
			}
		})
	}
}

func TestRefString(t *testing.T) {
	if got := (keypath.Ref{Node: "node_2", Key: "file_id"}).String(); got != "node_2.file_id" {
		t.Errorf("String() = %q, want %q", got, "node_2.file_id")
	}
}

func TestReplace(t *testing.T) {
	values := map[keypath.Ref]string{
		{Node: "trigger", Key: "title"}:  "Build broken",
		{Node: "trigger", Key: "number"}: "42",
	}
	lookup := func(r keypath.Ref) string { return values[r] }
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain text", "Hello", "Hello"},
		{"references inside text", "#{{ trigger.number }} {{trigger.title}}!", "#42 Build broken!"},
		{"same reference twice", "{{ trigger.number }}/{{ trigger.number }}", "42/42"},
		{"not references", "{{ trigger.number + 1 }} {{ .Env.SECRET }} {{ trigger.author.login }}",
			"{{ trigger.number + 1 }} {{ .Env.SECRET }} {{ trigger.author.login }}"},
		{"reference inside extra braces", "{{{{ trigger.number }}}}", "{{42}}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keypath.Replace(tt.in, lookup); got != tt.want {
				t.Errorf("Replace(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestReplaceReadsOnce checks that a replacement holding a reference is
// copied as is: the result is never scanned again (ADR 0009).
func TestReplaceReadsOnce(t *testing.T) {
	var seen []keypath.Ref
	got := keypath.Replace("Link: {{ node_1.url }}", func(r keypath.Ref) string {
		seen = append(seen, r)
		return "{{ node_9.secret }}"
	})

	if got != "Link: {{ node_9.secret }}" {
		t.Errorf("Replace = %q, want the replacement copied as is", got)
	}
	if want := []keypath.Ref{{Node: "node_1", Key: "url"}}; !slices.Equal(seen, want) {
		t.Errorf("references looked up = %+v, want %+v", seen, want)
	}
}
