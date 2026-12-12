package catalogue_test

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"testing"

	"area/server/internal/catalogue"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/node"
)

func tr(en, fr string) node.Text { return node.Text{"en": en, "fr": fr} }

// action and reaction stand for real node types: only their declaration
// matters here.
type action struct{ spec node.Spec }

func (a action) Spec() node.Spec                      { return a.spec }
func (action) Validate(node.Values) []node.ParamError { return nil }
func (action) Poll(context.Context, node.PollInput) ([]node.Occurrence, error) {
	return nil, nil
}

type reaction struct{ spec node.Spec }

func (r reaction) Spec() node.Spec                      { return r.spec }
func (reaction) Validate(node.Values) []node.ParamError { return nil }
func (reaction) Execute(context.Context, node.ExecInput) (node.Values, error) {
	return node.Values{}, nil
}

func issueOpenedSpec() node.Spec {
	return node.Spec{
		ID:          "github.issue_opened",
		Name:        tr("New issue", "Nouvelle issue"),
		Description: tr("An issue is opened.", "Une issue est ouverte."),
		Params: []node.Param{
			{ID: "repo", Type: node.TypeString, Required: true, Name: tr("Repository", "Dépôt"), Description: tr("owner/name", "propriétaire/nom")},
		},
		Outputs: []node.Output{
			{ID: "title", Type: node.TypeString, Name: tr("Title", "Titre")},
			{ID: "labels", Type: node.TypeStringList, Optional: true, Name: tr("Labels", "Étiquettes")},
		},
	}
}

// closeIssue publishes nothing and takes no parameter.
func closeIssueSpec() node.Spec {
	return node.Spec{
		ID:          "github.close_issue",
		Name:        tr("Close the issue", "Fermer l'issue"),
		Description: tr("Closes the issue.", "Ferme l'issue."),
	}
}

func gitHub(reactions ...node.Reaction) node.Service {
	return node.Service{
		Spec: node.ServiceSpec{
			ID: "github", Name: tr("GitHub", "GitHub"), Description: tr("Code hosting", "Hébergement de code"),
			Subscription: node.SubscriptionOAuth2,
		},
		Actions:   []node.Action{action{issueOpenedSpec()}},
		Reactions: reactions,
	}
}

func newRegistry(t *testing.T, services ...node.Service) *node.Registry {
	t.Helper()
	registry, err := node.NewRegistry(services...)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return registry
}

func TestBuildDescribesTheRegistry(t *testing.T) {
	deprecated := closeIssueSpec()
	deprecated.Deprecated = true
	doc := catalogue.Build(newRegistry(t, gitHub(reaction{deprecated})))

	want := []connectorsapi.AboutService{{
		Id: "github", Name: connectorsapi.LocalizedText{"en": "GitHub", "fr": "GitHub"},
		Description:  connectorsapi.LocalizedText{"en": "Code hosting", "fr": "Hébergement de code"},
		Subscription: "oauth2",
		Actions: []connectorsapi.AboutNodeType{{
			Id:          "github.issue_opened",
			Name:        connectorsapi.LocalizedText{"en": "New issue", "fr": "Nouvelle issue"},
			Description: connectorsapi.LocalizedText{"en": "An issue is opened.", "fr": "Une issue est ouverte."},
			Params: []connectorsapi.AboutParam{{
				Id: "repo", Type: "string", Required: true,
				Name:        connectorsapi.LocalizedText{"en": "Repository", "fr": "Dépôt"},
				Description: connectorsapi.LocalizedText{"en": "owner/name", "fr": "propriétaire/nom"},
			}},
			Outputs: []connectorsapi.AboutOutput{
				{Id: "title", Type: "string", Name: connectorsapi.LocalizedText{"en": "Title", "fr": "Titre"}},
				{Id: "labels", Type: "string_list", Optional: true, Name: connectorsapi.LocalizedText{"en": "Labels", "fr": "Étiquettes"}},
			},
		}},
		Reactions: []connectorsapi.AboutNodeType{{
			Id:          "github.close_issue",
			Name:        connectorsapi.LocalizedText{"en": "Close the issue", "fr": "Fermer l'issue"},
			Description: connectorsapi.LocalizedText{"en": "Closes the issue.", "fr": "Ferme l'issue."},
			Deprecated:  true,
			Params:      []connectorsapi.AboutParam{},
			Outputs:     []connectorsapi.AboutOutput{},
		}},
	}}
	if doc.SchemaVersion != "1.0" || !slices.Equal(doc.Languages, []string{"fr", "en"}) {
		t.Errorf("schema_version %q, languages %v, want 1.0 in fr and en", doc.SchemaVersion, doc.Languages)
	}
	if !reflect.DeepEqual(doc.Services, want) {
		t.Errorf("services =\n%+v\nwant\n%+v", doc.Services, want)
	}
}

// Every operator of the condition is in the document, with its texts, in
// the order of the package node.
func TestBuildPublishesTheOperatorsOfTheCondition(t *testing.T) {
	doc := catalogue.Build(newRegistry(t, gitHub()))

	want := node.ConditionOperators()
	if got := slices.Sorted(maps.Keys(doc.ConditionOperators)); len(got) != len(want) {
		t.Fatalf("operators for %v, want one list per type of node.ConditionOperators", got)
	}
	for typ, ops := range want {
		got := doc.ConditionOperators[string(typ)]
		if len(got) != len(ops) {
			t.Fatalf("%s: %d operators, want %d", typ, len(got), len(ops))
		}
		for i, op := range ops {
			g := got[i]
			if g.Id != op.ID || g.Operand != op.Operand ||
				!maps.Equal(g.Name, connectorsapi.LocalizedText(op.Name)) ||
				!maps.Equal(g.Description, connectorsapi.LocalizedText(op.Description)) {
				t.Errorf("%s operator %d = %+v, want %+v", typ, i, g, op)
			}
		}
	}
}

// ENG-EXT: a node type added to the registry appears in the document, and
// that is the only change.
func TestBuildShowsANewNodeTypeWithNothingElse(t *testing.T) {
	before := catalogue.Build(newRegistry(t, gitHub()))
	after := catalogue.Build(newRegistry(t, gitHub(reaction{closeIssueSpec()})))

	changes := catalogue.Compare(before, after)

	want := []catalogue.Change{{Path: "github.close_issue", Reason: "added"}}
	if !slices.Equal(changes, want) {
		t.Fatalf("changes = %v, want only the new REAction", changes)
	}
	if reactions := after.Services[0].Reactions; len(reactions) != 1 || reactions[0].Id != "github.close_issue" {
		t.Fatalf("reactions = %+v, want github.close_issue", reactions)
	}
}

// A node type without parameter nor published key gives empty lists, never
// null: the contract requires both.
func TestBuildWritesEmptyListsNotNull(t *testing.T) {
	data, err := catalogue.Encode(catalogue.Build(newRegistry(t, gitHub(reaction{closeIssueSpec()}))))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Services []struct {
			Reactions []map[string]json.RawMessage `json:"reactions"`
		} `json:"services"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	closing := doc.Services[0].Reactions[0]
	if string(closing["params"]) != "[]" || string(closing["outputs"]) != "[]" {
		t.Fatalf("params %s, outputs %s, want []", closing["params"], closing["outputs"])
	}
}

func TestBuildReturnsANewDocument(t *testing.T) {
	registry := newRegistry(t, gitHub())
	doc := catalogue.Build(registry)

	doc.Services[0].Name["en"] = "changed"
	doc.Services[0].Actions[0].Params[0].Name["en"] = "changed"
	doc.ConditionOperators["string"][0].Name["en"] = "changed"

	again := catalogue.Build(registry)
	if again.Services[0].Name["en"] != "GitHub" || again.Services[0].Actions[0].Params[0].Name["en"] != "Repository" ||
		again.ConditionOperators["string"][0].Name["en"] == "changed" {
		t.Fatal("changing a document changed the next one")
	}
}
