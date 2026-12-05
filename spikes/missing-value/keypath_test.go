package keypath

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func date(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

// outputs reprend le workflow du MVP : une issue GitHub sans corps, et un message Discord déjà envoyé.
func outputs() Outputs {
	return Outputs{
		"trigger": {
			"title":      {Kind: String, Str: "Le build casse"},
			"body":       {Kind: String, Missing: true},
			"number":     {Kind: Number, Num: 42},
			"labels":     {Kind: StringList, List: []string{"bug", "docs"}},
			"created_at": {Kind: Datetime, Time: date("2026-12-05T15:00:00+01:00")},
			"locked":     {Kind: Boolean, Bool: false},
		},
		"node_1": {
			"message_url": {Kind: String, Str: "{{ node_9.secret }}"},
		},
	}
}

func TestText(t *testing.T) {
	cases := []struct {
		name string
		in   Value
		want string
	}{
		{"nombre entier", Value{Kind: Number, Num: 42}, "42"},
		{"nombre décimal", Value{Kind: Number, Num: 3.5}, "3.5"},
		{"booléen", Value{Kind: Boolean, Bool: true}, "true"},
		{"date ramenée en UTC", Value{Kind: Datetime, Time: date("2026-12-05T15:00:00+01:00")}, "2026-12-05T14:00:00Z"},
		{"liste", Value{Kind: StringList, List: []string{"bug", "docs"}}, "bug, docs"},
		{"liste vide", Value{Kind: StringList}, ""},
	}
	for _, c := range cases {
		if got := Text(c.in); got != c.want {
			t.Errorf("%s : %q au lieu de %q", c.name, got, c.want)
		}
	}
}

func TestSubstituteText(t *testing.T) {
	cases := []struct {
		name, template, want string
		missing              []string
	}{
		{"valeurs présentes", "#{{ trigger.number }} {{trigger.title}} ({{ trigger.labels }})",
			"#42 Le build casse (bug, docs)", nil},
		{"valeur manquante remplacée par du vide", "Corps : {{ trigger.body }}.", "Corps : .", []string{"trigger.body"}},
		{"date en UTC", "Ouverte le {{ trigger.created_at }}", "Ouverte le 2026-12-05T14:00:00Z", nil},
		{"valeur jamais réinterprétée", "Lien : {{ node_1.message_url }}", "Lien : {{ node_9.secret }}", nil},
		{"texte hors syntaxe recopié", "{{ Trigger.title }} et {{ trigger }}", "{{ Trigger.title }} et {{ trigger }}", nil},
	}
	for _, c := range cases {
		got, missing := SubstituteText(c.template, outputs())
		if got != c.want || !slices.Equal(missing, c.missing) {
			t.Errorf("%s : %q, manquants %v ; attendu %q, manquants %v", c.name, got, missing, c.want, c.missing)
		}
	}
}

func TestResolveTyped(t *testing.T) {
	v, err := ResolveTyped("{{ trigger.number }}", outputs())
	if err != nil || v.Num != 42 {
		t.Errorf("nombre présent : %v, %v", v, err)
	}
	if _, err := ResolveTyped("{{ trigger.body }}", outputs()); !errors.Is(err, ErrMissingValue) {
		t.Errorf("valeur manquante dans un paramètre typé : %v au lieu de missing_value", err)
	}
	if _, err := ResolveTyped("n° {{ trigger.number }}", outputs()); err == nil {
		t.Error("un paramètre typé qui n'est pas un key path seul devrait être refusé")
	}
}

func TestEvaluatePresent(t *testing.T) {
	cases := []struct {
		left, op, right string
		want            bool
	}{
		{"{{ trigger.labels }}", "contains", "bug", true},
		{"{{ trigger.labels }}", "contains", "bu", false},
		{"{{ trigger.labels }}", "not_contains", "wontfix", true},
		{"{{ trigger.title }}", "contains", "build", true},
		{"{{ trigger.title }}", "contains", "Build", false},
		{"{{ trigger.title }}", "is_not_empty", "", true},
		{"{{ trigger.number }}", "greater_than", "40", true},
		{"{{ trigger.number }}", "equals", "42", true},
		{"{{ trigger.created_at }}", "equals", "2026-12-05T14:00:00Z", true},
		{"{{ trigger.created_at }}", "less_than", "2026-12-05T14:30:00Z", true},
		{"{{ trigger.locked }}", "is_false", "", true},
	}
	for _, c := range cases {
		got, err := Evaluate(Condition{c.left, c.op, c.right}, outputs())
		if err != nil || got != c.want {
			t.Errorf("%s %s %q : %v (%v) au lieu de %v", c.left, c.op, c.right, got, err, c.want)
		}
	}
}

func TestEvaluateMissing(t *testing.T) {
	out := outputs()
	out["trigger"]["labels"] = Value{Kind: StringList, Missing: true}
	out["trigger"]["number"] = Value{Kind: Number, Missing: true}
	out["trigger"]["locked"] = Value{Kind: Boolean, Missing: true}
	cases := []struct {
		left, op string
		want     bool
	}{
		{"{{ trigger.body }}", "is_empty", true},
		{"{{ trigger.body }}", "is_not_empty", false},
		{"{{ trigger.body }}", "equals", false},
		{"{{ trigger.body }}", "not_equals", true},
		{"{{ trigger.body }}", "contains", false},
		{"{{ trigger.body }}", "not_contains", true},
		{"{{ trigger.labels }}", "contains", false},
		{"{{ trigger.labels }}", "not_contains", true},
		{"{{ trigger.labels }}", "is_empty", true},
		{"{{ trigger.number }}", "greater_than", false},
		{"{{ trigger.number }}", "less_than", false},
		{"{{ trigger.number }}", "equals", false},
		{"{{ trigger.number }}", "not_equals", true},
		{"{{ trigger.locked }}", "is_true", false},
		{"{{ trigger.locked }}", "is_false", false},
	}
	for _, c := range cases {
		got, err := Evaluate(Condition{c.left, c.op, "1"}, out)
		if err != nil || got != c.want {
			t.Errorf("manquant, %s %s : %v (%v) au lieu de %v", c.left, c.op, got, err, c.want)
		}
	}
}

func TestCheckOutputs(t *testing.T) {
	decls := []KeyDecl{{"title", String, false}, {"body", String, true}}
	got, err := CheckOutputs(decls, map[string]Value{"title": {Kind: String, Str: "x"}})
	if err != nil || !got["body"].Missing {
		t.Errorf("clé facultative absente : %v, %v ; elle devrait être publiée comme manquante", got, err)
	}
	if _, err := CheckOutputs(decls, map[string]Value{"body": {Kind: String}}); !errors.Is(err, errNonConforming) {
		t.Errorf("clé obligatoire absente : %v ; le nœud qui publie devrait échouer", err)
	}
	wrong := map[string]Value{"title": {Kind: Number, Num: 1}}
	if _, err := CheckOutputs(decls, wrong); !errors.Is(err, errNonConforming) {
		t.Errorf("mauvais type : %v ; le nœud qui publie devrait échouer", err)
	}
}
