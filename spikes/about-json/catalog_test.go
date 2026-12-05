package catalog

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"testing"
)

var update = flag.Bool("update", false, "réécrit testdata/about.example.json")

const golden = "testdata/about.example.json"

func clone(d Document) Document {
	b, _ := json.Marshal(d)
	var c Document
	_ = json.Unmarshal(b, &c)
	return c
}

func TestExampleIsValid(t *testing.T) {
	for _, err := range Validate(Example()) {
		t.Error(err)
	}
}

// TestExampleMatchesGolden montre que le document vient du registre, octet pour octet, dans un ordre stable.
func TestExampleMatchesGolden(t *testing.T) {
	got, err := json.MarshalIndent(Example(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *update {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s ne correspond pas au registre (relancer avec -update après vérification) : %v", golden, err)
	}
}

// TestNoUndeclaredBreak est le contrôle de CI : le catalogue actuel comparé à l'instantané committé.
func TestNoUndeclaredBreak(t *testing.T) {
	raw, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot Document
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	for _, c := range Breaking(Compare(snapshot, Example())) {
		t.Errorf("rupture non déclarée : %s, %s", c.Path, c.Reason)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(d *Document)
	}{
		{"traduction manquante", func(d *Document) { delete(d.Services[0].Actions[0].Name, "en") }},
		{"une seule langue", func(d *Document) { d.Languages = []string{"fr"} }},
		{"identifiant hors de son service", func(d *Document) { d.Services[1].Reactions[0].ID = "github.send_message" }},
		{"identifiant en double", func(d *Document) { d.Services[0].Reactions[0].ID = "github.issue_opened" }},
		{"type de clé inconnu", func(d *Document) { d.Services[0].Actions[0].Outputs[0].Type = "date" }},
		{"abonnement inconnu", func(d *Document) { d.Services[1].Subscription = "bot" }},
		{"version mal formée", func(d *Document) { d.SchemaVersion = "v1" }},
	}
	for _, c := range cases {
		d := clone(Example())
		c.mutate(&d)
		if len(Validate(d)) == 0 {
			t.Errorf("%s : le document devrait être refusé", c.name)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		name     string
		mutate   func(d *Document)
		breaking bool
	}{
		{"ajouter une REAction", func(d *Document) {
			n := d.Services[1].Reactions[0]
			n.ID = "discord.send_embed"
			d.Services[1].Reactions = append(d.Services[1].Reactions, n)
		}, false},
		{"ajouter un paramètre facultatif", func(d *Document) {
			d.Services[1].Reactions[0].Params = append(d.Services[1].Reactions[0].Params,
				Param{ID: "silent", Type: "boolean", Name: tr("Silencieux", "Silent"), Description: tr("Sans notification", "No notification")})
		}, false},
		{"ajouter une clé publiée", func(d *Document) {
			d.Services[0].Actions[0].Outputs = append(d.Services[0].Actions[0].Outputs, Output{ID: "author", Type: "string", Name: tr("Auteur", "Author")})
		}, false},
		{"rendre une clé obligatoire", func(d *Document) { d.Services[0].Actions[0].Outputs[1].Optional = false }, false},
		{"déprécier une Action", func(d *Document) { d.Services[0].Actions[0].Deprecated = true }, false},
		{"modifier un texte", func(d *Document) { d.Services[0].Name["fr"] = "GitHub.com" }, false},
		{"ajouter un opérateur", func(d *Document) {
			d.ConditionOperators["string"] = append(d.ConditionOperators["string"], op("starts_with", true, "commence par", "starts with"))
		}, false},
		{"retirer une Action non dépréciée", func(d *Document) { d.Services[0].Actions = nil }, true},
		{"ajouter un paramètre obligatoire", func(d *Document) {
			d.Services[1].Reactions[0].Params = append(d.Services[1].Reactions[0].Params,
				Param{ID: "thread", Type: "string", Required: true, Name: tr("Fil", "Thread"), Description: tr("Fil", "Thread")})
		}, true},
		{"rendre un paramètre facultatif", func(d *Document) { d.Services[0].Reactions[0].Params[0].Required = false }, false},
		{"changer le type d'un paramètre", func(d *Document) { d.Services[0].Reactions[0].Params[1].Type = "string" }, true},
		{"retirer une clé publiée", func(d *Document) { d.Services[0].Actions[0].Outputs = d.Services[0].Actions[0].Outputs[1:] }, true},
		{"rendre une clé facultative", func(d *Document) { d.Services[0].Actions[0].Outputs[0].Optional = true }, true},
		{"changer le type d'une clé", func(d *Document) { d.Services[0].Actions[0].Outputs[3].Type = "string" }, true},
		{"changer l'abonnement d'un service", func(d *Document) { d.Services[1].Subscription = "oauth2" }, true},
		{"retirer une langue", func(d *Document) { d.Languages = []string{"fr"} }, true},
		{"retirer un opérateur", func(d *Document) { d.ConditionOperators["boolean"] = d.ConditionOperators["boolean"][:1] }, true},
	}
	for _, c := range cases {
		cur := clone(Example())
		c.mutate(&cur)
		changes := Compare(Example(), cur)
		if len(changes) == 0 && c.name != "modifier un texte" {
			t.Errorf("%s : aucun changement détecté", c.name)
		}
		if got := len(Breaking(changes)) > 0; got != c.breaking {
			t.Errorf("%s : rupture %t au lieu de %t (%v)", c.name, got, c.breaking, changes)
		}
	}
}

// TestRemoveAfterDeprecation suit le cycle complet : déprécier, puis retirer, sans rupture à aucune étape.
func TestRemoveAfterDeprecation(t *testing.T) {
	v1 := Example()
	v2 := clone(v1)
	v2.Services[0].Actions[0].Deprecated = true
	v3 := clone(v2)
	v3.Services[0].Actions = nil
	if b := Breaking(Compare(v1, v2)); len(b) > 0 {
		t.Errorf("dépréciation : %v", b)
	}
	if b := Breaking(Compare(v2, v3)); len(b) > 0 {
		t.Errorf("retrait après dépréciation : %v", b)
	}
	if b := Breaking(Compare(v1, v3)); len(b) == 0 {
		t.Error("retrait direct, sans passer par la dépréciation : la rupture n'est pas détectée")
	}
}
