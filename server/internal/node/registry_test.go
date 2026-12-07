package node_test

import (
	"strings"
	"testing"

	"area/server/internal/node"
)

// withSpecs builds the GitHub test service after applying change to copies of
// its declarations, so that each case starts from a valid catalogue.
func withSpecs(change func(svc *node.ServiceSpec, action, reaction *node.Spec)) node.Service {
	svc := defaultGithub()
	action, reaction := issueOpenedSpec(), commentIssueSpec()
	change(&svc.Spec, &action, &reaction)
	return node.Service{
		Spec:      svc.Spec,
		Actions:   []node.Action{fakeAction{spec: action}},
		Reactions: []node.Reaction{fakeReaction{spec: reaction}},
	}
}

func TestNewRegistryAcceptsValidCatalogue(t *testing.T) {
	discord := node.Service{
		Spec: node.ServiceSpec{ID: "discord", Name: tr("Discord", "Discord"),
			Description: tr("Channel messages", "Messages des salons"), Subscription: node.SubscriptionNone},
		Reactions: []node.Reaction{fakeReaction{spec: node.Spec{
			ID: "discord.send_message", Name: tr("Send a message", "Envoyer un message"),
			Description: tr("Posts a message", "Publie un message"),
		}}},
	}

	reg, err := node.NewRegistry(defaultGithub(), discord)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}

	catalog := reg.Catalog()
	if len(catalog) != 2 || catalog[0].Spec.ID != "github" || catalog[1].Spec.ID != "discord" {
		t.Fatalf("Catalog() services = %+v, want github then discord, in registration order", catalog)
	}
	if got := catalog[0].Actions; len(got) != 1 || got[0].ID != "github.issue_opened" {
		t.Errorf("github actions = %+v", got)
	}
	if got := catalog[0].Reactions; len(got) != 1 || got[0].ID != "github.comment_issue" {
		t.Errorf("github reactions = %+v", got)
	}
	if got := catalog[1].Actions; got == nil || len(got) != 0 {
		t.Errorf("discord actions = %#v, want an empty, non-nil list", got)
	}
}

func TestNewRegistryAcceptsNoService(t *testing.T) {
	reg, err := node.NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry(): %v", err)
	}
	if got := reg.Catalog(); len(got) != 0 {
		t.Errorf("Catalog() = %+v, want empty", got)
	}
}

func TestLookup(t *testing.T) {
	reg, err := node.NewRegistry(defaultGithub())
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	tests := []struct {
		kind node.Kind
		id   string
		want bool
	}{
		{node.KindAction, "github.issue_opened", true},
		{node.KindReaction, "github.comment_issue", true},
		{node.KindReaction, "github.issue_opened", false},
		{node.KindAction, "github.comment_issue", false},
		{node.KindAction, "github.unknown", false},
	}
	for _, tt := range tests {
		spec, ok := reg.Lookup(tt.kind, tt.id)
		if ok != tt.want {
			t.Errorf("Lookup(%s, %q) found = %v, want %v", tt.kind, tt.id, ok, tt.want)
		}
		if ok && spec.ID != tt.id {
			t.Errorf("Lookup(%s, %q) returned spec %q", tt.kind, tt.id, spec.ID)
		}
	}
}

func TestNewRegistryRejectsBadDeclarations(t *testing.T) {
	tests := []struct {
		name     string
		services []node.Service
		want     string
	}{
		{"malformed service id", []node.Service{withSpecs(func(s *node.ServiceSpec, a, r *node.Spec) {
			s.ID = "GitHub"
			a.ID, r.ID = "GitHub.issue_opened", "GitHub.comment_issue"
		})}, `service "GitHub": malformed id`},
		{"duplicate service", []node.Service{defaultGithub(), defaultGithub()}, `service "github": duplicate id`},
		{"unknown subscription", []node.Service{withSpecs(func(s *node.ServiceSpec, _, _ *node.Spec) {
			s.Subscription = "api_key"
		})}, `service "github": unknown subscription "api_key"`},
		{"missing service translation", []node.Service{withSpecs(func(s *node.ServiceSpec, _, _ *node.Spec) {
			s.Name = node.Text{"en": "GitHub"}
		})}, `github.name: missing "fr" text`},
		{"blank translation", []node.Service{withSpecs(func(s *node.ServiceSpec, _, _ *node.Spec) {
			s.Description = tr("Issues", "  ")
		})}, `github.description: missing "fr" text`},
		{"service without node", []node.Service{{Spec: defaultGithub().Spec}}, `service "github": no action nor reaction`},
		{"node outside its service", []node.Service{withSpecs(func(_ *node.ServiceSpec, a, _ *node.Spec) {
			a.ID = "gitlab.issue_opened"
		})}, `node "gitlab.issue_opened": id must be "github.<name>"`},
		{"malformed node id", []node.Service{withSpecs(func(_ *node.ServiceSpec, a, _ *node.Spec) {
			a.ID = "github.Issue-Opened"
		})}, `node "github.Issue-Opened": id must be "github.<name>"`},
		{"duplicate node id", []node.Service{withSpecs(func(_ *node.ServiceSpec, a, r *node.Spec) {
			r.ID = a.ID
		})}, `node "github.issue_opened": duplicate id`},
		{"missing node translation", []node.Service{withSpecs(func(_ *node.ServiceSpec, a, _ *node.Spec) {
			a.Description = node.Text{"fr": "Une issue est ouverte"}
		})}, `github.issue_opened.description: missing "en" text`},
		{"malformed param id", []node.Service{withSpecs(func(_ *node.ServiceSpec, a, _ *node.Spec) {
			a.Params[0].ID = "Repo"
		})}, `github.issue_opened.params.Repo: malformed id`},
		{"duplicate param", []node.Service{withSpecs(func(_ *node.ServiceSpec, _, r *node.Spec) {
			r.Params[1].ID = "repo"
		})}, `github.comment_issue.params.repo: duplicate id`},
		{"unknown param type", []node.Service{withSpecs(func(_ *node.ServiceSpec, a, _ *node.Spec) {
			a.Params[0].Type = "integer"
		})}, `github.issue_opened.params.repo: unknown type "integer"`},
		{"missing param description", []node.Service{withSpecs(func(_ *node.ServiceSpec, a, _ *node.Spec) {
			a.Params[0].Description = nil
		})}, `github.issue_opened.params.repo.description: missing "en" text`},
		{"duplicate output", []node.Service{withSpecs(func(_ *node.ServiceSpec, a, _ *node.Spec) {
			a.Outputs[1].ID = "title"
		})}, `github.issue_opened.outputs.title: duplicate id`},
		{"unknown output type", []node.Service{withSpecs(func(_ *node.ServiceSpec, a, _ *node.Spec) {
			a.Outputs[0].Type = "object"
		})}, `github.issue_opened.outputs.title: unknown type "object"`},
		{"missing output name", []node.Service{withSpecs(func(_ *node.ServiceSpec, a, _ *node.Spec) {
			a.Outputs[0].Name = tr("", "Titre")
		})}, `github.issue_opened.outputs.title.name: missing "en" text`},
		{"nil action", []node.Service{{Spec: defaultGithub().Spec, Actions: []node.Action{nil}}},
			`service "github": nil action at index 0`},
		{"nil reaction", []node.Service{{Spec: defaultGithub().Spec, Reactions: []node.Reaction{nil}}},
			`service "github": nil reaction at index 0`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := node.NewRegistry(tt.services...)
			if err == nil {
				t.Fatalf("NewRegistry succeeded, want an error containing %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("NewRegistry error =\n%v\nwant it to contain %q", err, tt.want)
			}
		})
	}
}

func TestNewRegistryReportsEveryError(t *testing.T) {
	svc := withSpecs(func(s *node.ServiceSpec, a, r *node.Spec) {
		s.Subscription = "api_key"
		a.Params[0].Type = "integer"
		r.Outputs[0].Name = nil
	})

	_, err := node.NewRegistry(svc)
	if err == nil {
		t.Fatal("NewRegistry succeeded, want three errors")
	}
	for _, want := range []string{"unknown subscription", `unknown type "integer"`, "comment_url.name"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("NewRegistry error =\n%v\nwant it to contain %q", err, want)
		}
	}
}

func TestRegistryIsIsolatedFromMutation(t *testing.T) {
	spec := issueOpenedSpec()
	svc := defaultGithub()
	svc.Actions = []node.Action{fakeAction{spec: spec}}
	reg, err := node.NewRegistry(svc)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}

	// The node keeps the maps and slices it declared: changing them later
	// must not change the registry.
	spec.Name["en"] = "Changed by the node"
	spec.Params[0].Required = false
	// The caller gets copies: changing them must not change the registry.
	catalog := reg.Catalog()
	catalog[0].Spec.Name["en"] = "Changed by the caller"
	catalog[0].Actions[0].Outputs[0].ID = "changed"

	again := reg.Catalog()
	if got := again[0].Spec.Name["en"]; got != "GitHub" {
		t.Errorf("service name = %q, want GitHub", got)
	}
	action := again[0].Actions[0]
	if action.Name["en"] != "New issue" || !action.Params[0].Required || action.Outputs[0].ID != "title" {
		t.Errorf("action spec changed through an alias: %+v", action)
	}
	looked, _ := reg.Lookup(node.KindAction, "github.issue_opened")
	looked.Name["en"] = "Changed through Lookup"
	looked.Params[0].Name["en"] = "Changed through Lookup"
	if again, _ := reg.Lookup(node.KindAction, "github.issue_opened"); again.Name["en"] != "New issue" ||
		again.Params[0].Name["en"] != "Repository" {
		t.Errorf("Lookup spec changed through an alias: %+v", again)
	}
}
