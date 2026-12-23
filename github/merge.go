package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	gh "github.com/google/go-github/v93/github"
)

// ErrAlreadyMerged means GitHub refused the merge because the pull request
// is already merged, which is the outcome the user asked for. Was implemented
// as part of PLAN-0001.
var ErrAlreadyMerged = errors.New("github: pull request already merged")

// ErrNotMerged means GitHub answered the merge request without merging. Was
// implemented as part of PLAN-0001.
var ErrNotMerged = errors.New("github: pull request was not merged")

// ErrNotPullRequestURL means the stored subject URL is not a GitHub pull
// request API URL.
var ErrNotPullRequestURL = errors.New("github: not a pull request URL")

type mergeRequest struct {
	Method string `json:"merge_method"`
}

// MergePullRequest merges the pull request with a merge commit. It requests
// only the path of subjectURL, so the token is never sent to a host named by
// a notification. Was implemented as part of PLAN-0001.
func (c *Client) MergePullRequest(ctx context.Context, subjectURL string) error {
	err := c.ready()
	if err != nil {
		return err
	}

	path, err := pullRequestPath(subjectURL)
	if err != nil {
		return err
	}

	return c.write(ctx, func() error {
		req, err := c.api.NewRequest(ctx, http.MethodPut, path+"/merge", mergeRequest{Method: "merge"})
		if err != nil {
			return fmt.Errorf("github: merge %s: %w", path, err)
		}

		// GitHub can answer 2xx with merged false, so status alone is not success...
		var result gh.PullRequestMergeResult

		_, err = c.api.Do(req, &result)
		if err != nil {
			if alreadyMerged(err) {
				return ErrAlreadyMerged
			}

			return fmt.Errorf("github: merge %s: %w", path, err)
		}

		if result.Merged == nil || !*result.Merged {
			return fmt.Errorf("github: merge %s: %w", path, ErrNotMerged)
		}

		return nil
	})
}

// pullRequestPath returns the API path of a stored subject URL, so the merge
// request never follows a host named by a notification. Was implemented as
// part of PLAN-0001.
func pullRequestPath(subjectURL string) (string, error) {
	parsed, err := url.Parse(subjectURL)
	if err != nil {
		return "", fmt.Errorf("github: %q is not a subject URL: %w", subjectURL, err)
	}

	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 5 || parts[0] != "repos" || parts[3] != "pulls" {
		return "", fmt.Errorf("%w: %q", ErrNotPullRequestURL, subjectURL)
	}

	_, err = strconv.Atoi(parts[4])
	if err != nil {
		return "", fmt.Errorf("%w: %q", ErrNotPullRequestURL, subjectURL)
	}

	return strings.TrimLeft(parsed.EscapedPath(), "/"), nil
}

func alreadyMerged(err error) bool {
	response, ok := errors.AsType[*gh.ErrorResponse](err)
	if !ok {
		return false
	}

	return strings.Contains(strings.ToLower(response.Message), "already merged")
}
