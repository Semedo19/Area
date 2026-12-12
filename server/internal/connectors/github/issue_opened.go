package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"area/server/internal/node"
)

// listQuery lists every issue of a repository, open or already closed, the
// newest first. Pages of 30, the default of GitHub, rather than 100: a poll
// usually finds no new issue, and a page of 100 weighs 550 to 870 kB.
const listQuery = "direction=desc&per_page=30&sort=created&state=all"

// maxPages bounds one poll to 1020 issues, and a Link that loops to a few
// requests. The issues past it are lost without a trace: Poll cannot say that
// it stopped early, and the scheduler moves the cursor on (#49). It matters
// when the cursor stood still: while the Subscription of the trigger waits for
// a reconnection, which can take days, or after the scheduler was stopped
// (ADR 0010).
const maxPages = 34

// issueOpened detects the issues opened in a public repository, by polling
// the list of its issues (ADR 0010). It reads the newest first, and stops at
// the first one opened before the cursor. The occurrence id is the id of the
// issue, stable and never reused.
type issueOpened struct {
	apiURL string
}

func (issueOpened) Spec() node.Spec {
	return node.Spec{
		ID:          "github.issue_opened",
		Name:        node.Text{"en": "New issue", "fr": "Nouvelle issue"},
		Description: node.Text{"en": "An issue is opened in a public repository", "fr": "Une issue est ouverte dans un dépôt public"},
		Params:      []node.Param{repoParam()},
		Outputs: []node.Output{
			{ID: "title", Type: node.TypeString, Name: node.Text{"en": "Title", "fr": "Titre"}},
			{ID: "body", Type: node.TypeString, Optional: true, Name: node.Text{"en": "Description", "fr": "Description"}},
			{ID: "author", Type: node.TypeString, Name: node.Text{"en": "Author", "fr": "Auteur"}},
			{ID: "labels", Type: node.TypeStringList, Name: node.Text{"en": "Labels", "fr": "Labels"}},
			{ID: "url", Type: node.TypeString, Name: node.Text{"en": "Link", "fr": "Lien"}},
			{ID: "number", Type: node.TypeNumber, Name: node.Text{"en": "Number", "fr": "Numéro"}},
			{ID: "repo", Type: node.TypeString, Name: node.Text{"en": "Repository", "fr": "Dépôt"}},
		},
	}
}

func (issueOpened) Validate(params node.Values) []node.ParamError {
	return checkRepo(params)
}

func (a issueOpened) Poll(ctx context.Context, in node.PollInput) ([]node.Occurrence, error) {
	repo, _ := in.Params["repo"].(string)
	next := a.apiURL + "/repos/" + repo + "/issues?" + listQuery
	found := []node.Occurrence{}
	for pages := 0; next != "" && pages < maxPages; pages++ {
		issues, link, err := a.fetch(ctx, in.HTTP, next)
		if err != nil {
			return nil, err
		}
		reachedCursor := false
		for _, is := range issues {
			if is.CreatedAt.Before(in.Since) {
				reachedCursor = true
				break
			}
			if !is.isPullRequest() {
				found = append(found, is.occurrence(repo))
			}
		}
		if reachedCursor {
			break
		}
		if next, err = a.nextPage(link); err != nil {
			return nil, err
		}
	}
	return found, nil
}

// fetch reads one page of issues, and returns its Link header.
func (a issueOpened) fetch(ctx context.Context, client *http.Client, pageURL string) ([]issue, string, error) {
	resp, err := call(ctx, client, http.MethodGet, pageURL, nil,
		"repository not found: only public repositories can be watched")
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	var issues []issue
	if err := json.NewDecoder(resp.Body).Decode(&issues); err != nil {
		return nil, "", decodeFailure(err, "the issue list is not a JSON list of issues")
	}
	return issues, resp.Header.Get("Link"), nil
}

// nextPage returns the next page from the Link header, or "" on the last
// page. The link comes from the response: one on another host than the API
// would receive the user's token, so it is refused.
func (a issueOpened) nextPage(link string) (string, error) {
	for part := range strings.SplitSeq(link, ",") {
		target, params, ok := strings.Cut(strings.TrimSpace(part), ";")
		if !ok || !strings.Contains(params, `rel="next"`) {
			continue
		}
		next := strings.Trim(strings.TrimSpace(target), "<>")
		if !sameOrigin(next, a.apiURL) {
			return "", node.Permanent(node.CodeInvalidResponse, "the next page of the issue list is on another host")
		}
		return next, nil
	}
	return "", nil
}

func sameOrigin(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	return errA == nil && errB == nil && ua.Scheme == ub.Scheme && ua.Host == ub.Host
}

// issue holds the fields read from an item of the issue list.
type issue struct {
	ID        *int64                  `json:"id"`
	Number    int64                   `json:"number"`
	Title     string                  `json:"title"`
	Body      *string                 `json:"body"`
	HTMLURL   string                  `json:"html_url"`
	CreatedAt time.Time               `json:"created_at"`
	User      struct{ Login string }  `json:"user"`
	Labels    []struct{ Name string } `json:"labels"`
	// PullRequest is set on a pull request, which the list also holds.
	PullRequest json.RawMessage `json:"pull_request"`
}

func (is issue) isPullRequest() bool {
	return len(is.PullRequest) > 0 && string(is.PullRequest) != "null"
}

// occurrence publishes the keys of the declaration, repo as the trigger's
// parameter gives it, so that a REAction can name the same repository. A
// missing id leaves the occurrence id empty, which the registry rejects.
func (is issue) occurrence(repo string) node.Occurrence {
	labels := make([]string, len(is.Labels))
	for i, l := range is.Labels {
		labels[i] = l.Name
	}
	outputs := node.Values{
		"title":  is.Title,
		"author": is.User.Login,
		"labels": labels,
		"url":    is.HTMLURL,
		"number": is.Number,
		"repo":   repo,
	}
	// null when the issue has no description: the optional key is then
	// missing (ADR 0009).
	if is.Body != nil {
		outputs["body"] = *is.Body
	}
	id := ""
	if is.ID != nil {
		id = strconv.FormatInt(*is.ID, 10)
	}
	return node.Occurrence{ID: id, At: is.CreatedAt, Outputs: outputs}
}
