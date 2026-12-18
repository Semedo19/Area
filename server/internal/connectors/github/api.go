package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"area/server/internal/node"
	"area/server/internal/outbound"
)

// repoPattern is owner/repository as GitHub names them.
var repoPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,39}/[A-Za-z0-9._-]{1,100}$`)

// repoParam declares the repository parameter of every node type.
func repoParam() node.Param {
	return node.Param{
		ID: "repo", Type: node.TypeString, Required: true,
		Name: node.Text{"en": "Repository", "fr": "Dépôt"},
		Description: node.Text{
			"en": "As owner/repository, e.g. octocat/hello-world. Public repositories only.",
			"fr": "Sous la forme propriétaire/dépôt, par exemple octocat/hello-world. Dépôts publics uniquement.",
		},
	}
}

// checkRepo refuses a repository that is not owner/repository. It is checked
// before it goes into a URL path.
func checkRepo(params node.Values) []node.ParamError {
	repo, ok := params["repo"].(string)
	if !ok {
		return nil
	}
	_, name, _ := strings.Cut(repo, "/")
	if !repoPattern.MatchString(repo) || name == "." || name == ".." {
		return []node.ParamError{{Param: "repo", Reason: "must be owner/repository, as in github.com/owner/repository"}}
	}
	return nil
}

// call sends one request to the API, with a JSON body when payload is not
// nil, and returns the response of a success: the caller closes its body.
// A failure is classified for GitHub, and notFound is the message of a 404.
func call(ctx context.Context, client *http.Client, method, url string, payload any, notFound string) (*http.Response, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, node.Permanent(node.CodeInvalidParams, "cannot encode the request")
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, node.Permanent(node.CodeInvalidParams, "cannot build the request")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if failure := outbound.Classify(resp, err); failure != nil {
		if resp != nil {
			_ = resp.Body.Close()
		}
		return nil, githubFailure(resp, failure, notFound)
	}
	return resp, nil
}

// githubFailure adjusts the classification of outbound.Classify to GitHub.
// Past its rate limit, GitHub often answers 403 rather than 429, with no
// request left or a Retry-After: that is temporary, not a refusal. With the
// public_repo scope, a private repository answers 404 (ADR 0019): notFound
// says so.
func githubFailure(resp *http.Response, failure *node.Error, notFound string) *node.Error {
	switch {
	case failure.Code == node.CodeForbidden &&
		(resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != ""):
		return node.Temporary(node.CodeRateLimited, "GitHub rate limit reached")
	case failure.Code == node.CodeNotFound:
		return node.Permanent(node.CodeNotFound, notFound)
	}
	return failure
}

// decodeFailure tells a body that is not the JSON expected, a permanent
// failure described by what, from a body cut by the network or by the size
// limit. An empty body ends at io.EOF before any value; a cut one, at
// io.ErrUnexpectedEOF.
func decodeFailure(err error, what string) *node.Error {
	var syntax *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &typeErr) || errors.Is(err, io.EOF) {
		return node.Permanent(node.CodeInvalidResponse, what)
	}
	return outbound.Classify(nil, err)
}

// nextPage returns the next page from the Link header, or "" on the last
// page. The link comes from the response: one on another host than the API
// would receive the user's token, so it is refused. what names the list in
// the error.
func nextPage(link, apiURL, what string) (string, error) {
	for part := range strings.SplitSeq(link, ",") {
		target, params, ok := strings.Cut(strings.TrimSpace(part), ";")
		if !ok || !strings.Contains(params, `rel="next"`) {
			continue
		}
		next := strings.Trim(strings.TrimSpace(target), "<>")
		if !sameOrigin(next, apiURL) {
			return "", node.Permanent(node.CodeInvalidResponse, "the next page of "+what+" is on another host")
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
