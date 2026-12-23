package github

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"

	"area/server/internal/node"
	"area/server/internal/outbound"
)

// maxCommentRunes is the longest comment GitHub accepts.
const maxCommentRunes = 65536

// commentIssue posts a comment on an issue of a public repository. Its
// parameters usually come from the trigger: {{ trigger.repo }},
// {{ trigger.number }} and a text with key paths (ADR 0009).
//
// A retry may post the comment twice, when GitHub created it but the run saw
// a temporary failure: a timeout that lost the answer, or a 5xx sent after
// the comment was written. ADR 0013 accepts that limit, since ENG-RETRY, which
// would have protected the REActions with side effects, left the selection at
// M2.
type commentIssue struct {
	apiURL string
}

func (commentIssue) Spec() node.Spec {
	return node.Spec{
		ID:          "github.comment_issue",
		Name:        node.Text{"en": "Comment on an issue", "fr": "Commenter une issue"},
		Description: node.Text{"en": "Posts a comment on an issue of a public repository", "fr": "Publie un commentaire sur une issue d'un dépôt public"},
		Params: []node.Param{
			repoParam(),
			{
				ID: "number", Type: node.TypeNumber, Required: true,
				Name: node.Text{"en": "Issue number", "fr": "Numéro de l'issue"},
				Description: node.Text{
					"en": "The number shown after # on GitHub, e.g. 42.",
					"fr": "Le numéro affiché après # sur GitHub, par exemple 42.",
				},
			},
			{
				ID: "text", Type: node.TypeString, Required: true,
				Name: node.Text{"en": "Comment", "fr": "Commentaire"},
				Description: node.Text{
					"en": "Markdown, 65536 characters at most.",
					"fr": "En Markdown, 65536 caractères au plus.",
				},
			},
		},
		Outputs: []node.Output{
			{ID: "comment_url", Type: node.TypeString, Name: node.Text{"en": "Comment link", "fr": "Lien du commentaire"}},
		},
	}
}

// Validate checks the literal values when a workflow is saved, and the final
// ones before Execute: a text made only of missing key paths is then empty,
// and GitHub would refuse it.
func (commentIssue) Validate(params node.Values) []node.ParamError {
	problems := checkRepo(params)
	if n, ok := params["number"].(float64); ok && (n < 1 || n != math.Trunc(n) || n > 1<<53) {
		problems = append(problems, node.ParamError{Param: "number", Reason: "must be a whole number from 1"})
	}
	if text, ok := params["text"].(string); ok {
		switch {
		case strings.TrimSpace(text) == "":
			problems = append(problems, node.ParamError{Param: "text", Reason: "must not be empty"})
		case utf8.RuneCountInString(text) > maxCommentRunes:
			problems = append(problems, node.ParamError{Param: "text", Reason: fmt.Sprintf("must be %d characters at most", maxCommentRunes)})
		}
	}
	return problems
}

func (c commentIssue) Execute(ctx context.Context, in node.ExecInput) (node.Values, error) {
	repo, _ := in.Params["repo"].(string)
	number, _ := in.Params["number"].(float64)
	text, _ := in.Params["text"].(string)
	url := fmt.Sprintf("%s/repos/%s/issues/%d/comments", c.apiURL, repo, int64(number))
	resp, err := call(ctx, in.HTTP, http.MethodPost, url, map[string]string{"body": text},
		"issue not found: only the issues of public repositories can be commented on")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	var created struct {
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		return nil, outbound.DecodeFailure(err, "the created comment is not a JSON object")
	}
	// An empty link counts as missing: the registry then fails the node.
	out := node.Values{}
	if created.HTMLURL != "" {
		out["comment_url"] = created.HTMLURL
	}
	return out, nil
}
