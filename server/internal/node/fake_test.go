package node_test

import (
	"context"

	"area/server/internal/node"
)

func tr(en, fr string) node.Text { return node.Text{"en": en, "fr": fr} }

// fakeAction and fakeReaction stand for real node types. Each field left nil
// keeps the default behaviour: no extra validation, nothing found, no output.
type fakeAction struct {
	spec     node.Spec
	validate func(node.Values) []node.ParamError
	poll     func(context.Context, node.PollInput) ([]node.Occurrence, error)
}

func (a fakeAction) Spec() node.Spec { return a.spec }

func (a fakeAction) Validate(params node.Values) []node.ParamError {
	if a.validate == nil {
		return nil
	}
	return a.validate(params)
}

func (a fakeAction) Poll(ctx context.Context, in node.PollInput) ([]node.Occurrence, error) {
	if a.poll == nil {
		return nil, nil
	}
	return a.poll(ctx, in)
}

type fakeReaction struct {
	spec     node.Spec
	validate func(node.Values) []node.ParamError
	execute  func(context.Context, node.ExecInput) (node.Values, error)
}

func (r fakeReaction) Spec() node.Spec { return r.spec }

func (r fakeReaction) Validate(params node.Values) []node.ParamError {
	if r.validate == nil {
		return nil
	}
	return r.validate(params)
}

func (r fakeReaction) Execute(ctx context.Context, in node.ExecInput) (node.Values, error) {
	if r.execute == nil {
		return node.Values{}, nil
	}
	return r.execute(ctx, in)
}

func issueOpenedSpec() node.Spec {
	return node.Spec{
		ID:          "github.issue_opened",
		Name:        tr("New issue", "Nouvelle issue"),
		Description: tr("An issue is opened", "Une issue est ouverte"),
		Params: []node.Param{
			{ID: "repo", Type: node.TypeString, Required: true, Name: tr("Repository", "Dépôt"),
				Description: tr("As owner/repository", "Sous la forme propriétaire/dépôt")},
		},
		Outputs: []node.Output{
			{ID: "title", Type: node.TypeString, Name: tr("Title", "Titre")},
			{ID: "body", Type: node.TypeString, Optional: true, Name: tr("Body", "Description")},
			{ID: "labels", Type: node.TypeStringList, Name: tr("Labels", "Labels")},
			{ID: "number", Type: node.TypeNumber, Name: tr("Number", "Numéro")},
		},
	}
}

// commentIssueSpec declares one parameter of each type, to cover every
// conversion.
func commentIssueSpec() node.Spec {
	param := func(id string, typ node.Type, required bool) node.Param {
		return node.Param{ID: id, Type: typ, Required: required, Name: tr(id, id), Description: tr(id, id)}
	}
	return node.Spec{
		ID:          "github.comment_issue",
		Name:        tr("Comment on an issue", "Commenter une issue"),
		Description: tr("Adds a comment", "Ajoute un commentaire"),
		Params: []node.Param{
			param("repo", node.TypeString, true),
			param("number", node.TypeNumber, true),
			param("text", node.TypeString, true),
			param("locked", node.TypeBoolean, false),
			param("due", node.TypeDatetime, false),
			param("labels", node.TypeStringList, false),
		},
		Outputs: []node.Output{
			{ID: "comment_url", Type: node.TypeString, Name: tr("Comment link", "Lien du commentaire")},
			{ID: "created_at", Type: node.TypeDatetime, Optional: true, Name: tr("Created at", "Créé le")},
			{ID: "pinned", Type: node.TypeBoolean, Optional: true, Name: tr("Pinned", "Épinglé")},
			{ID: "comment_id", Type: node.TypeNumber, Optional: true, Name: tr("Comment id", "Id du commentaire")},
			{ID: "mentions", Type: node.TypeStringList, Optional: true, Name: tr("Mentions", "Mentions")},
		},
	}
}

func githubService(action fakeAction, reaction fakeReaction) node.Service {
	return node.Service{
		Spec: node.ServiceSpec{
			ID:           "github",
			Name:         tr("GitHub", "GitHub"),
			Description:  tr("Issues of your repositories", "Issues de vos dépôts"),
			Subscription: node.SubscriptionOAuth2,
		},
		Actions:   []node.Action{action},
		Reactions: []node.Reaction{reaction},
	}
}

func defaultGithub() node.Service {
	return githubService(fakeAction{spec: issueOpenedSpec()}, fakeReaction{spec: commentIssueSpec()})
}
