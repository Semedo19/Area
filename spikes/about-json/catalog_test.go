package catalog

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

var update = flag.Bool("update", false, "réécrit testdata/about.example.json, sauf en cas de rupture")

const golden = "testdata/about.example.json"

// baselineEnv nomme la variable par laquelle la CI d'une PR passe l'instantané de la branche cible. Sans elle, en
// local, la référence est l'instantané committé.
const baselineEnv = "ABOUT_BASELINE"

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

// TestExampleMatchesGolden montre que le document vient du registre, octet pour octet, dans un ordre stable. Avec
// -update, il réécrit l'instantané, sauf si le changement est une rupture.
func TestExampleMatchesGolden(t *testing.T) {
	if *update {
		breaks, err := UpdateSnapshot(golden, Example())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range breaks {
			t.Errorf("instantané non réécrit, rupture : %s, %s", c.Path, c.Reason)
		}
	}
	got, err := Encode(Example())
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(golden)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s ne correspond pas au registre (relancer avec -update après vérification) : %v", golden, err)
	}
}

// TestNoUndeclaredBreak est le contrôle de CI : le registre comparé à la référence, l'instantané de la branche cible
// sur une PR.
func TestNoUndeclaredBreak(t *testing.T) {
	reference := golden
	if p := os.Getenv(baselineEnv); p != "" {
		reference = p
	}
	breaks, err := Undeclared(reference, Example())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range breaks {
		t.Errorf("rupture non déclarée : %s, %s", c.Path, c.Reason)
	}
}

func writeSnapshot(t *testing.T, path string, d Document) {
	t.Helper()
	data, err := Encode(d)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// keyTypeChanged rejoue la rupture de la revue : la clé number de github.issue_opened passe de number à string.
func keyTypeChanged() Document {
	d := clone(Example())
	d.Services[0].Actions[0].Outputs[3].Type = "string"
	return d
}

// TestUpdateRefusesBreak : -update n'écrit pas une rupture, et laisse l'instantané intact.
func TestUpdateRefusesBreak(t *testing.T) {
	path := filepath.Join(t.TempDir(), "about.json")
	writeSnapshot(t, path, Example())
	before, _ := os.ReadFile(path)
	breaks, err := UpdateSnapshot(path, keyTypeChanged())
	if err != nil {
		t.Fatal(err)
	}
	if len(breaks) == 0 {
		t.Error("la rupture a été écrite dans l'instantané")
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("l'instantané a changé malgré la rupture")
	}
}

// TestUpdateWritesCompatibleChange : -update écrit un ajout, et l'instantané correspond ensuite au registre.
func TestUpdateWritesCompatibleChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "about.json")
	writeSnapshot(t, path, Example())
	cur := clone(Example())
	cur.Services[0].Actions[0].Outputs = append(cur.Services[0].Actions[0].Outputs, Output{ID: "author", Type: "string", Name: tr("Auteur", "Author")})
	breaks, err := UpdateSnapshot(path, cur)
	if err != nil || len(breaks) > 0 {
		t.Fatalf("ajout refusé : %v %v", breaks, err)
	}
	want, _ := Encode(cur)
	if got, _ := os.ReadFile(path); !bytes.Equal(got, want) {
		t.Error("l'instantané ne contient pas l'ajout")
	}
}

// TestBaselineCatchesUpdatedSnapshot rejoue le scénario de la revue : la PR change le type d'une clé et met
// l'instantané à jour. Comparée à son propre instantané, la rupture passe ; comparée à celui de main, elle est
// arrêtée.
func TestBaselineCatchesUpdatedSnapshot(t *testing.T) {
	dir := t.TempDir()
	mainSnapshot, prSnapshot := filepath.Join(dir, "main.json"), filepath.Join(dir, "pr.json")
	writeSnapshot(t, mainSnapshot, Example())
	writeSnapshot(t, prSnapshot, keyTypeChanged())
	if breaks, err := Undeclared(prSnapshot, keyTypeChanged()); err != nil || len(breaks) > 0 {
		t.Errorf("contre l'instantané de la PR, aucune rupture n'est attendue : %v %v", breaks, err)
	}
	breaks, err := Undeclared(mainSnapshot, keyTypeChanged())
	if err != nil {
		t.Fatal(err)
	}
	if len(breaks) != 1 || breaks[0].Path != "github.issue_opened.outputs.number" {
		t.Errorf("contre l'instantané de main, une rupture sur outputs.number est attendue : %v", breaks)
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
		{"description d'opérateur manquante", func(d *Document) { d.ConditionOperators["boolean"][0].Description = Text{} }},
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
			d.ConditionOperators["string"] = append(d.ConditionOperators["string"], Operator{ID: "starts_with", Operand: true,
				Name: tr("commence par", "starts with"), Description: tr("Vrai si la valeur commence par celle de droite.", "True if the value starts with the right-hand one.")})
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

// TestDeprecatedUses : un type déprécié est refusé dans un nouveau workflow et accepté dans un workflow qui
// l'utilisait déjà.
func TestDeprecatedUses(t *testing.T) {
	d := clone(Example())
	d.Services[0].Actions[0].Deprecated = true
	nodes := map[string]string{"trigger": "github.issue_opened", "node_1": "discord.send_message"}
	cases := []struct {
		name     string
		catalog  Document
		previous []string
		refused  []string
	}{
		{"nouveau workflow", d, nil, []string{"trigger"}},
		{"workflow qui l'utilisait déjà", d, []string{"github.issue_opened", "discord.send_message"}, nil},
		{"workflow existant qui l'ajoute", d, []string{"github.comment_issue", "discord.send_message"}, []string{"trigger"}},
		{"aucun type déprécié", Example(), nil, nil},
	}
	for _, c := range cases {
		var refused []string
		for _, e := range DeprecatedUses(c.catalog, nodes, c.previous) {
			if e.Code != "deprecated_node_type" || e.Args["type"] != nodes[e.Path] {
				t.Errorf("%s : erreur mal formée %+v", c.name, e)
			}
			refused = append(refused, e.Path)
		}
		if !slices.Equal(refused, c.refused) {
			t.Errorf("%s : refusés %v au lieu de %v", c.name, refused, c.refused)
		}
	}
}
