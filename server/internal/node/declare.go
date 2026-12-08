package node

import (
	"regexp"
	"slices"
	"strings"
)

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func (b *builder) checkNode(serviceID string, s Spec) {
	name, ok := strings.CutPrefix(s.ID, serviceID+".")
	if !ok || !idPattern.MatchString(name) {
		b.fail("node %q: id must be %q, name in lowercase letters, digits and _", s.ID, serviceID+".<name>")
	} else if _, dup := b.entries[s.ID]; dup {
		b.fail("node %q: duplicate id", s.ID)
	}
	b.checkText(s.ID+".name", s.Name)
	b.checkText(s.ID+".description", s.Description)

	params := map[string]bool{}
	for _, p := range s.Params {
		path := s.ID + ".params." + p.ID
		b.checkField(path, p.ID, p.Type, params)
		b.checkText(path+".name", p.Name)
		b.checkText(path+".description", p.Description)
	}
	outputs := map[string]bool{}
	for _, o := range s.Outputs {
		path := s.ID + ".outputs." + o.ID
		b.checkField(path, o.ID, o.Type, outputs)
		b.checkText(path+".name", o.Name)
	}
}

// checkField checks a parameter or published key, whose id must be unique
// among the fields already seen.
func (b *builder) checkField(path, id string, typ Type, seen map[string]bool) {
	switch {
	case !idPattern.MatchString(id):
		b.fail("%s: malformed id, want lowercase letters, digits and _", path)
	case seen[id]:
		b.fail("%s: duplicate id", path)
	}
	seen[id] = true
	if !slices.Contains(types, typ) {
		b.fail("%s: unknown type %q", path, typ)
	}
}

// checkText requires a non-blank text in every language.
func (b *builder) checkText(path string, t Text) {
	for _, lang := range Languages() {
		if strings.TrimSpace(t[lang]) == "" {
			b.fail("%s: missing %q text", path, lang)
		}
	}
}
