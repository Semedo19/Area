package catalogue_test

import (
	"slices"
	"testing"

	"area/server/internal/catalogue"
	"area/server/internal/generated/connectorsapi"
)

func text(s string) connectorsapi.LocalizedText { return connectorsapi.LocalizedText{"en": s, "fr": s} }

// base is a catalogue of one service, one Action, one REAction and two
// operators. Each call returns a new document, that a test may change.
func base() connectorsapi.About {
	return connectorsapi.About{
		SchemaVersion: "1.0",
		Languages:     []string{"fr", "en"},
		Services: []connectorsapi.AboutService{{
			Id: "github", Name: text("GitHub"), Description: text("GitHub"), Subscription: "oauth2",
			Actions: []connectorsapi.AboutNodeType{{
				Id: "github.issue_opened", Name: text("New issue"), Description: text("New issue"),
				Params: []connectorsapi.AboutParam{
					{Id: "repo", Type: "string", Required: true, Name: text("Repository"), Description: text("owner/name")},
					{Id: "labels", Type: "string_list", Name: text("Labels"), Description: text("Labels")},
				},
				Outputs: []connectorsapi.AboutOutput{
					{Id: "title", Type: "string", Name: text("Title")},
					{Id: "body", Type: "string", Optional: true, Name: text("Body")},
					{Id: "number", Type: "number", Name: text("Number")},
				},
			}},
			Reactions: []connectorsapi.AboutNodeType{{
				Id: "github.comment", Name: text("Comment"), Description: text("Comment"),
				Params: []connectorsapi.AboutParam{
					{Id: "repo", Type: "string", Required: true, Name: text("Repository"), Description: text("owner/name")},
					{Id: "body", Type: "string", Required: true, Name: text("Text"), Description: text("Text")},
				},
				Outputs: []connectorsapi.AboutOutput{{Id: "url", Type: "string", Name: text("Address")}},
			}},
		}},
		ConditionOperators: map[string][]connectorsapi.ConditionOperator{
			"string": {
				{Id: "equals", Operand: true, Name: text("is equal to"), Description: text("Same text.")},
				{Id: "is_empty", Name: text("is empty"), Description: text("No text.")},
			},
		},
	}
}

// The parts of base that the cases change.
func issueOpened(doc *connectorsapi.About) *connectorsapi.AboutNodeType {
	return &doc.Services[0].Actions[0]
}

func comment(doc *connectorsapi.About) *connectorsapi.AboutNodeType {
	return &doc.Services[0].Reactions[0]
}

// change is what a case expects, the reason aside.
type change struct {
	path     string
	breaking bool
}

// TestCompare classifies the changes that ADR 0012 lists, compatible or
// breaking, one at a time.
func TestCompare(t *testing.T) {
	tests := []struct {
		name   string
		change func(*connectorsapi.About)
		want   []change
	}{
		{"nothing", func(*connectorsapi.About) {}, nil},
		{"change a text", func(d *connectorsapi.About) {
			issueOpened(d).Name = text("Issue opened")
			d.ConditionOperators["string"][0].Description = text("The same text.")
		}, nil},

		{"add a service", func(d *connectorsapi.About) {
			d.Services = append(d.Services, connectorsapi.AboutService{Id: "chat", Subscription: "none",
				Reactions: []connectorsapi.AboutNodeType{{Id: "chat.post"}}})
		}, []change{{"chat.post", false}}},
		{"add a REAction", func(d *connectorsapi.About) {
			d.Services[0].Reactions = append(d.Services[0].Reactions, connectorsapi.AboutNodeType{Id: "github.close_issue"})
		}, []change{{"github.close_issue", false}}},
		{"add an optional parameter", func(d *connectorsapi.About) {
			issueOpened(d).Params = append(issueOpened(d).Params, connectorsapi.AboutParam{Id: "state", Type: "string"})
		}, []change{{"github.issue_opened.params.state", false}}},
		{"add a published key", func(d *connectorsapi.About) {
			issueOpened(d).Outputs = append(issueOpened(d).Outputs, connectorsapi.AboutOutput{Id: "author", Type: "string"})
		}, []change{{"github.issue_opened.outputs.author", false}}},
		{"add an operator", func(d *connectorsapi.About) {
			d.ConditionOperators["string"] = append(d.ConditionOperators["string"], connectorsapi.ConditionOperator{Id: "contains", Operand: true})
		}, []change{{"condition_operators.string.contains", false}}},
		{"add the operators of a type", func(d *connectorsapi.About) {
			d.ConditionOperators["boolean"] = []connectorsapi.ConditionOperator{{Id: "is_true"}}
		}, []change{{"condition_operators.boolean.is_true", false}}},
		{"add a language", func(d *connectorsapi.About) {
			d.Languages = append(d.Languages, "de")
		}, []change{{"languages.de", false}}},
		{"make a parameter optional", func(d *connectorsapi.About) {
			comment(d).Params[1].Required = false
		}, []change{{"github.comment.params.body", false}}},
		{"make a published key required", func(d *connectorsapi.About) {
			issueOpened(d).Outputs[1].Optional = false
		}, []change{{"github.issue_opened.outputs.body", false}}},
		{"deprecate", func(d *connectorsapi.About) {
			issueOpened(d).Deprecated = true
		}, []change{{"github.issue_opened", false}}},

		{"remove an Action that is not deprecated", func(d *connectorsapi.About) {
			d.Services[0].Actions = []connectorsapi.AboutNodeType{}
		}, []change{{"github.issue_opened", true}}},
		{"move an Action to the REActions", func(d *connectorsapi.About) {
			d.Services[0].Reactions = append(d.Services[0].Reactions, *issueOpened(d))
			d.Services[0].Actions = []connectorsapi.AboutNodeType{}
		}, []change{{"github.issue_opened", true}}},
		{"remove a parameter", func(d *connectorsapi.About) {
			issueOpened(d).Params = issueOpened(d).Params[:1]
		}, []change{{"github.issue_opened.params.labels", true}}},
		{"change the type of a parameter", func(d *connectorsapi.About) {
			issueOpened(d).Params[1].Type = "string"
		}, []change{{"github.issue_opened.params.labels", true}}},
		{"add a required parameter", func(d *connectorsapi.About) {
			comment(d).Params = append(comment(d).Params, connectorsapi.AboutParam{Id: "number", Type: "number", Required: true})
		}, []change{{"github.comment.params.number", true}}},
		{"make a parameter required", func(d *connectorsapi.About) {
			issueOpened(d).Params[1].Required = true
		}, []change{{"github.issue_opened.params.labels", true}}},
		{"remove a published key", func(d *connectorsapi.About) {
			comment(d).Outputs = []connectorsapi.AboutOutput{}
		}, []change{{"github.comment.outputs.url", true}}},
		{"change the type of a published key", func(d *connectorsapi.About) {
			issueOpened(d).Outputs[2].Type = "string"
		}, []change{{"github.issue_opened.outputs.number", true}}},
		{"make a published key optional", func(d *connectorsapi.About) {
			issueOpened(d).Outputs[0].Optional = true
		}, []change{{"github.issue_opened.outputs.title", true}}},
		{"change the subscription of a service", func(d *connectorsapi.About) {
			d.Services[0].Subscription = "none"
		}, []change{{"github", true}}},
		{"remove a language", func(d *connectorsapi.About) {
			d.Languages = []string{"en"}
		}, []change{{"languages.fr", true}}},
		{"remove an operator", func(d *connectorsapi.About) {
			d.ConditionOperators["string"] = d.ConditionOperators["string"][:1]
		}, []change{{"condition_operators.string.is_empty", true}}},
		{"change the operand of an operator", func(d *connectorsapi.About) {
			d.ConditionOperators["string"][1].Operand = true
		}, []change{{"condition_operators.string.is_empty", true}}},

		{"several changes, sorted by path", func(d *connectorsapi.About) {
			issueOpened(d).Params = issueOpened(d).Params[:1]
			comment(d).Outputs = append(comment(d).Outputs, connectorsapi.AboutOutput{Id: "id", Type: "number"})
			issueOpened(d).Outputs = append(issueOpened(d).Outputs, connectorsapi.AboutOutput{Id: "author", Type: "string"})
		}, []change{
			{"github.comment.outputs.id", false},
			{"github.issue_opened.outputs.author", false},
			{"github.issue_opened.params.labels", true},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cur := base()
			tt.change(&cur)

			changes := catalogue.Compare(base(), cur)

			var got []change
			for _, c := range changes {
				if c.Reason == "" {
					t.Errorf("%s: no reason", c.Path)
				}
				got = append(got, change{c.Path, c.Breaking})
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("changes = %v, want %v", changes, tt.want)
			}
		})
	}
}

// Removing a node type is compatible only once a previous version has
// deprecated it: the snapshot of main must already show the deprecation.
func TestRemoveAfterDeprecation(t *testing.T) {
	deprecated := base()
	issueOpened(&deprecated).Deprecated = true
	removed := base()
	removed.Services[0].Actions = []connectorsapi.AboutNodeType{}

	if breaks := catalogue.Breaking(catalogue.Compare(base(), deprecated)); breaks != nil {
		t.Fatalf("deprecating: %v, want no break", breaks)
	}
	if breaks := catalogue.Breaking(catalogue.Compare(deprecated, removed)); breaks != nil {
		t.Fatalf("removing after the deprecation: %v, want no break", breaks)
	}
	if breaks := catalogue.Breaking(catalogue.Compare(base(), removed)); len(breaks) != 1 {
		t.Fatalf("removing at once: %v, want one break", breaks)
	}
}
