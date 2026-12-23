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
	"area/server/internal/outbound"
)

// runLookback is how long before the cursor the runs are read again. GitHub
// lists the runs by creation date, and only filters on it, while a failure
// is dated by the end of its run (ADR 0010): a run created before the cursor
// may fail after it. Three runs are never seen, without a trace:
//   - a run that lasts longer than runLookback. A job on a GitHub-hosted
//     runner stops at 6 h; a workflow of several jobs in a row, or one
//     waiting for an approval, can last longer;
//   - a re-run started more than runLookback after its run was created: it
//     keeps the created_at of the first attempt. As it also keeps its id, it
//     only matters when the first attempt did not fail;
//   - a run past the maxRunPages pages of a poll (see below).
const runLookback = 24 * time.Hour

// runsPerPage and maxRunPages bound one poll to 300 runs, the newest first.
// The bound is the time a poll is given (config.ReactionTimeout, 12 s), not
// the 1000 runs GitHub returns at most for a filtered list: a page of 100 runs
// weighs about 1.4 MB and took 2.7 to 3.3 s on 18/12/2026, so 10 pages would
// run past the timeout. A poll that times out leaves the cursor in place, and
// its window then only grows: after a pause of the scheduler, an active
// repository would never be polled again. Past the bound, the runs created
// earliest in the window are lost without a trace, and the scheduler moves
// the cursor on, as for issueOpened (#49).
//
// Unlike issueOpened, each poll reads the whole lookback window, so pages of
// 100 rather than 30: about three times fewer requests against the 5000 an
// hour of the user's token, which all the watches of the user share (#245).
// Each poll still downloads that whole window, about 1.4 MB per 100 runs,
// even when no run failed.
const (
	runsPerPage = 100
	maxRunPages = 3
)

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
//
// With a branch, only the runs of the watched repository count: a pull
// request from a fork runs here with the fork's branch as head_branch, often
// its main, and would otherwise pass for a failure of our main. The
// repositories are compared by id, not by name: after a rename, GitHub still
// redirects the name the user typed, while full_name gives the new one.
// Without a branch, every failed run counts, those of forks included: a
// stranger's pull request that fails starts the workflow.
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
					"en": "Only the runs of this branch of the repository, e.g. main, not those of pull requests from forks. Every run when empty.",
					"fr": "Seulement les runs de cette branche du dépôt, par exemple main, sans ceux des pull requests venues d'un fork. Tous les runs si vide.",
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
// in.Since. A run shows up as completed in the list a little after its
// updated_at: the margin of the scheduler, which polls from its cursor minus
// SCHEDULER_POLL_MARGIN, covers that delay. It is the one assumption that
// keeps a failure from being missed between two polls.
func (a workflowRunFailed) Poll(ctx context.Context, in node.PollInput) ([]node.Occurrence, error) {
	repo, _ := in.Params["repo"].(string)
	branch, _ := in.Params["branch"].(string)
	// exclude_pull_requests drops the pull_requests field of each run, which
	// is not read here, and halves a page: 1.4 MB rather than 3.0 MB for 100
	// runs. It does not leave out the runs of pull requests.
	query := url.Values{
		"status":                {"completed"},
		"created":               {">=" + in.Since.Add(-runLookback).UTC().Format(time.RFC3339)},
		"exclude_pull_requests": {"true"},
		"per_page":              {strconv.Itoa(runsPerPage)},
	}
	if branch != "" {
		query.Set("branch", branch)
	}
	next := a.apiURL + "/repos/" + repo + "/actions/runs?" + query.Encode()
	found := []node.Occurrence{}
	for pages := 0; next != "" && pages < maxRunPages; pages++ {
		runs, link, err := a.fetch(ctx, in.HTTP, next)
		if err != nil {
			return nil, err
		}
		for _, r := range runs {
			if failedConclusions[r.Conclusion] && !r.UpdatedAt.Before(in.Since) && (branch == "" || r.ranHere()) {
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
		return nil, "", outbound.DecodeFailure(err, "the run list is not a JSON object with a list of runs")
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
	// Repository is the watched repository; HeadRepository, the one of the
	// code that ran: a fork for a pull request from a fork.
	Repository     struct{ ID *int64 } `json:"repository"`
	HeadRepository struct{ ID *int64 } `json:"head_repository"`
}

// ranHere tells a run of the repository's own code from one of a fork. A
// missing id cannot be told apart, so it counts as a fork.
func (r workflowRun) ranHere() bool {
	return r.Repository.ID != nil && r.HeadRepository.ID != nil && *r.Repository.ID == *r.HeadRepository.ID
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
