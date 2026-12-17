package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"area/server/internal/node"
)

// runLookback is how long before the cursor the runs are read again. GitHub
// lists the runs by creation date, and only filters on it, while a failure
// is dated by the end of its run (ADR 0010): a run created before the cursor
// may fail after it. A run that lasts longer than runLookback is never seen,
// without a trace. A job on a GitHub-hosted runner stops at 6 h; a workflow
// of several jobs in a row, or one waiting for an approval, can last longer.
const runLookback = 24 * time.Hour

// failedConclusions are the conclusions of a run that broke on its own: a
// failed step, a job past its timeout, and a workflow that could not start,
// such as an invalid file. A cancelled run is left out: someone, or a newer
// run of the same concurrency group, stopped it on purpose.
var failedConclusions = map[string]bool{"failure": true, "timed_out": true, "startup_failure": true}

// branchPattern accepts a git branch name, without the characters git
// refuses in a ref, spaces and control characters included.
var branchPattern = regexp.MustCompile(`^[^\x00-\x20\x7f~^:?*\[\\]{1,255}$`)

// workflowRunFailed detects the GitHub Actions runs of a public repository
// that end in failure, by polling the list of its completed runs (ADR 0010).
// The API filters on status=completed only: startup_failure is no status of
// its own, so the conclusions are filtered here. The occurrence id is the id
// of the run: a re-run keeps it, so a re-run that fails again does not start
// the workflow a second time (ADR 0010).
type workflowRunFailed struct {
	apiURL string
}

func (workflowRunFailed) Spec() node.Spec {
	return node.Spec{
		ID:          "github.workflow_run_failed",
		Name:        node.Text{"en": "Failed workflow run", "fr": "Run en échec"},
		Description: node.Text{"en": "A GitHub Actions run fails in a public repository", "fr": "Un run GitHub Actions échoue dans un dépôt public"},
		Params: []node.Param{
			repoParam(),
			{
				ID: "branch", Type: node.TypeString,
				Name: node.Text{"en": "Branch", "fr": "Branche"},
				Description: node.Text{
					"en": "Only the runs of this branch, e.g. main. Every branch when empty.",
					"fr": "Seulement les runs de cette branche, par exemple main. Toutes les branches si vide.",
				},
			},
		},
		Outputs: []node.Output{
			{ID: "workflow", Type: node.TypeString, Name: node.Text{"en": "Workflow", "fr": "Workflow"}},
			{ID: "title", Type: node.TypeString, Name: node.Text{"en": "Run title", "fr": "Titre du run"}},
			{ID: "branch", Type: node.TypeString, Optional: true, Name: node.Text{"en": "Branch", "fr": "Branche"}},
			{ID: "commit", Type: node.TypeString, Name: node.Text{"en": "Commit", "fr": "Commit"}},
			{ID: "author", Type: node.TypeString, Name: node.Text{"en": "Author", "fr": "Auteur"}},
			{ID: "conclusion", Type: node.TypeString, Name: node.Text{"en": "Conclusion", "fr": "Conclusion"}},
			{ID: "url", Type: node.TypeString, Name: node.Text{"en": "Link", "fr": "Lien"}},
			{ID: "repo", Type: node.TypeString, Name: node.Text{"en": "Repository", "fr": "Dépôt"}},
		},
	}
}

func (workflowRunFailed) Validate(params node.Values) []node.ParamError {
	problems := checkRepo(params)
	if branch, ok := params["branch"].(string); ok && branch != "" && !branchPattern.MatchString(branch) {
		problems = append(problems, node.ParamError{Param: "branch", Reason: "must be a branch name, without spaces"})
	}
	return problems
}

// Poll reads the completed runs created since runLookback before in.Since,
// the newest first, and keeps the failed ones that ended at or after
// in.Since.
func (a workflowRunFailed) Poll(ctx context.Context, in node.PollInput) ([]node.Occurrence, error) {
	repo, _ := in.Params["repo"].(string)
	branch, _ := in.Params["branch"].(string)
	query := url.Values{
		"status":                {"completed"},
		"created":               {">=" + in.Since.Add(-runLookback).UTC().Format(time.RFC3339)},
		"exclude_pull_requests": {"true"},
		"per_page":              {"30"},
	}
	if branch != "" {
		query.Set("branch", branch)
	}
	next := a.apiURL + "/repos/" + repo + "/actions/runs?" + query.Encode()
	found := []node.Occurrence{}
	for pages := 0; next != "" && pages < maxPages; pages++ {
		runs, link, err := a.fetch(ctx, in.HTTP, next)
		if err != nil {
			return nil, err
		}
		for _, r := range runs {
			if failedConclusions[r.Conclusion] && !r.UpdatedAt.Before(in.Since) {
				found = append(found, r.occurrence(repo))
			}
		}
		if next, err = nextPage(link, a.apiURL, "the run list"); err != nil {
			return nil, err
		}
	}
	return found, nil
}

// fetch reads one page of runs, and returns its Link header.
func (a workflowRunFailed) fetch(ctx context.Context, client *http.Client, pageURL string) ([]workflowRun, string, error) {
	resp, err := call(ctx, client, http.MethodGet, pageURL, nil,
		"repository not found: only public repositories can be watched")
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	var list struct {
		Runs *[]workflowRun `json:"workflow_runs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, "", decodeFailure(err, "the run list is not a JSON object with a list of runs")
	}
	if list.Runs == nil {
		return nil, "", node.Permanent(node.CodeInvalidResponse, "the run list has no workflow_runs")
	}
	return *list.Runs, resp.Header.Get("Link"), nil
}

// workflowRun holds the fields read from an item of the run list.
type workflowRun struct {
	ID           *int64  `json:"id"`
	Name         string  `json:"name"`
	DisplayTitle string  `json:"display_title"`
	HeadBranch   *string `json:"head_branch"`
	HeadSHA      string  `json:"head_sha"`
	Conclusion   string  `json:"conclusion"`
	HTMLURL      string  `json:"html_url"`
	// UpdatedAt is the end of a completed run: GitHub gives no completed_at.
	UpdatedAt time.Time              `json:"updated_at"`
	Actor     struct{ Login string } `json:"actor"`
}

// occurrence publishes the keys of the declaration, repo as the trigger's
// parameter gives it, so that a REAction can name the same repository. A
// missing id leaves the occurrence id empty, which the registry rejects.
func (r workflowRun) occurrence(repo string) node.Occurrence {
	outputs := node.Values{
		"workflow":   r.Name,
		"title":      r.DisplayTitle,
		"commit":     r.HeadSHA,
		"author":     r.Actor.Login,
		"conclusion": r.Conclusion,
		"url":        r.HTMLURL,
		"repo":       repo,
	}
	// null for a run with no branch: the optional key is then missing
	// (ADR 0009).
	if r.HeadBranch != nil {
		outputs["branch"] = *r.HeadBranch
	}
	id := ""
	if r.ID != nil {
		id = strconv.FormatInt(*r.ID, 10)
	}
	return node.Occurrence{ID: id, At: r.UpdatedAt, Outputs: outputs}
}
