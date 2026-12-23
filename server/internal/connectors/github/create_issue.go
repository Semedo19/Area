package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"area/server/internal/node"
	"area/server/internal/outbound"
)

// maxBodyRunes is the longest issue description GitHub accepts, as for a
// comment.
const maxBodyRunes = 65536

// maxTitleRunes is the longest issue title GitHub accepts: past it, GitHub
// answers 422. A longer title is cut to fit, ending with an ellipsis.
const maxTitleRunes = 256

// createIssue opens an issue in a public repository. Its title and
// description usually hold key paths of the trigger, such as
// {{ trigger.workflow }} and {{ trigger.url }} after a failed run (ADR 0009).
//
// GitHub sets the labels only for a user with push access to the repository,
// and drops them silently otherwise: the issue is still opened. The node then
// succeeds, and publishes the labels GitHub did set, so that the run shows
// which ones were left out.
//
// A title often holds {{ trigger.title }}, the title of a pull request or the
// first line of a commit, which can be long: past maxTitleRunes, it is cut
// rather than failing the node.
//
// A retry may open the issue twice, when GitHub created it but the run saw a
// temporary failure, as for commentIssue: a limit accepted by ADR 0013, since
// ENG-RETRY, which would have protected the REActions with side effects, left
// the selection at M2.
type createIssue struct {
	apiURL string
}

func (createIssue) Spec() node.Spec {
	return node.Spec{
		ID:          "github.create_issue",
		Name:        node.Text{"en": "Open an issue", "fr": "Créer une issue"},
		Description: node.Text{"en": "Opens an issue in a public repository", "fr": "Ouvre une issue dans un dépôt public"},
		Params: []node.Param{
			repoParam(),
			{
				ID: "title", Type: node.TypeString, Required: true,
				Name: node.Text{"en": "Title", "fr": "Titre"},
				Description: node.Text{
					"en": "One line, shown at the top of the issue. Cut to 256 characters, ending with …, when longer.",
					"fr": "Une ligne, affichée en tête de l'issue. Coupée à 256 caractères, terminée par …, si elle est plus longue.",
				},
			},
			{
				ID: "body", Type: node.TypeString,
				Name: node.Text{"en": "Description", "fr": "Description"},
				Description: node.Text{
					"en": "Markdown, 65536 characters at most.",
					"fr": "En Markdown, 65536 caractères au plus.",
				},
			},
			{
				ID: "labels", Type: node.TypeStringList,
				Name: node.Text{"en": "Labels", "fr": "Labels"},
				Description: node.Text{
					"en": "Set only if you can push to the repository; otherwise GitHub opens the issue without them.",
					"fr": "Posés seulement si vous pouvez pousser sur le dépôt ; sinon GitHub ouvre l'issue sans eux.",
				},
			},
		},
		Outputs: []node.Output{
			{ID: "number", Type: node.TypeNumber, Name: node.Text{"en": "Number", "fr": "Numéro"}},
			{ID: "url", Type: node.TypeString, Name: node.Text{"en": "Link", "fr": "Lien"}},
			{ID: "labels", Type: node.TypeStringList, Name: node.Text{"en": "Labels set", "fr": "Labels posés"}},
		},
	}
}

// Validate checks the literal values when a workflow is saved, and the final
// ones before Execute: a title made only of missing key paths is then empty,
// and GitHub would refuse it.
func (createIssue) Validate(params node.Values) []node.ParamError {
	problems := checkRepo(params)
	if title, ok := params["title"].(string); ok && strings.TrimSpace(title) == "" {
		problems = append(problems, node.ParamError{Param: "title", Reason: "must not be empty"})
	}
	if body, ok := params["body"].(string); ok && utf8.RuneCountInString(body) > maxBodyRunes {
		problems = append(problems, node.ParamError{Param: "body", Reason: fmt.Sprintf("must be %d characters at most", maxBodyRunes)})
	}
	if labels, ok := params["labels"].([]string); ok {
		for _, label := range labels {
			if strings.TrimSpace(label) == "" {
				problems = append(problems, node.ParamError{Param: "labels", Reason: "must not hold an empty label"})
				break
			}
		}
	}
	return problems
}

func (c createIssue) Execute(ctx context.Context, in node.ExecInput) (node.Values, error) {
	repo, _ := in.Params["repo"].(string)
	title, _ := in.Params["title"].(string)
	payload := map[string]any{"title": cutTitle(title)}
	if body, ok := in.Params["body"].(string); ok && body != "" {
		payload["body"] = body
	}
	if labels, ok := in.Params["labels"].([]string); ok && len(labels) > 0 {
		payload["labels"] = labels
	}
	resp, err := call(ctx, in.HTTP, http.MethodPost, c.apiURL+"/repos/"+repo+"/issues", payload,
		"repository not found: issues can be opened in public repositories only")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	var created struct {
		Number  *int64                  `json:"number"`
		HTMLURL string                  `json:"html_url"`
		Labels  []struct{ Name string } `json:"labels"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		return nil, outbound.DecodeFailure(err, "the created issue is not a JSON object")
	}
	labels := make([]string, len(created.Labels))
	for i, l := range created.Labels {
		labels[i] = l.Name
	}
	// A missing number or an empty link counts as missing: the registry then
	// fails the node.
	out := node.Values{"labels": labels}
	if created.Number != nil {
		out["number"] = *created.Number
	}
	if created.HTMLURL != "" {
		out["url"] = created.HTMLURL
	}
	return out, nil
}

// cutTitle returns title, or its first maxTitleRunes-1 characters and an
// ellipsis when it is longer than GitHub accepts.
func cutTitle(title string) string {
	if utf8.RuneCountInString(title) <= maxTitleRunes {
		return title
	}
	return string([]rune(title)[:maxTitleRunes-1]) + "…"
}
