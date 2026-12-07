package catalog

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	idPattern      = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	versionPattern = regexp.MustCompile(`^[1-9][0-9]*\.(0|[1-9][0-9]*)$`)
	valueTypes     = []string{"string", "number", "boolean", "datetime", "string_list"}
	subscriptions  = []string{"oauth2", "none"}
)

// Validate renvoie toutes les erreurs du document : textes non traduits, identifiants mal formés ou en double,
// types inconnus. Il tourne au démarrage du serveur et dans les tests, pas chez les clients.
func Validate(d Document) []error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if !versionPattern.MatchString(d.SchemaVersion) {
		fail("schema_version %q n'est pas de la forme majeure.mineure", d.SchemaVersion)
	}
	if len(d.Languages) < 2 {
		fail("au moins deux langues sont attendues")
	}
	text := func(where string, t Text) {
		for _, lang := range d.Languages {
			if strings.TrimSpace(t[lang]) == "" {
				fail("%s : texte manquant en %q", where, lang)
			}
		}
	}
	seen := map[string]bool{}
	for _, s := range d.Services {
		if !idPattern.MatchString(s.ID) || seen[s.ID] {
			fail("service %q : identifiant mal formé ou en double", s.ID)
		}
		seen[s.ID] = true
		if !slices.Contains(subscriptions, s.Subscription) {
			fail("service %q : abonnement %q inconnu", s.ID, s.Subscription)
		}
		text(s.ID+".name", s.Name)
		text(s.ID+".description", s.Description)
		for _, n := range slices.Concat(s.Actions, s.Reactions) {
			validateNode(s.ID, n, seen, text, fail)
		}
	}
	for typ, ops := range d.ConditionOperators {
		if !slices.Contains(valueTypes, typ) {
			fail("opérateurs pour le type inconnu %q", typ)
		}
		for _, o := range ops {
			text("operator "+typ+"."+o.ID, o.Name)
			text("operator "+typ+"."+o.ID+".description", o.Description)
		}
	}
	return errs
}

func validateNode(service string, n Node, seen map[string]bool, text func(string, Text), fail func(string, ...any)) {
	local, ok := strings.CutPrefix(n.ID, service+".")
	if !ok || !idPattern.MatchString(local) || seen[n.ID] {
		fail("nœud %q : identifiant mal formé, hors de son service ou en double", n.ID)
	}
	seen[n.ID] = true
	text(n.ID+".name", n.Name)
	text(n.ID+".description", n.Description)
	fields := map[string]bool{}
	check := func(kind, id, typ string, name Text) {
		if !idPattern.MatchString(id) || fields[kind+id] {
			fail("%s %s.%s : identifiant mal formé ou en double", kind, n.ID, id)
		}
		fields[kind+id] = true
		if !slices.Contains(valueTypes, typ) {
			fail("%s %s.%s : type %q inconnu", kind, n.ID, id, typ)
		}
		text(n.ID+"."+id, name)
	}
	for _, p := range n.Params {
		check("paramètre", p.ID, p.Type, p.Name)
		text(n.ID+"."+p.ID+".description", p.Description)
	}
	for _, o := range n.Outputs {
		check("clé", o.ID, o.Type, o.Name)
	}
}
