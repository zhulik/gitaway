package github

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrSubjectUnavailable means the subject was deleted or the token may not
// read it, such as a private repository without the repo scope.
var ErrSubjectUnavailable = errors.New("github: subject is unavailable")

// Subject is what a thread's pull request, issue, commit or release tells us
// beyond the notification itself. Author is nil when GitHub knows no account.
// Draft is whether a pull request is still a draft, and was implemented as
// part of PLAN-0001.
type Subject struct {
	Author *User
	State  string
	Merged bool
	Draft  bool
}

type subjectUser struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatar_url"`
	ID        int64  `json:"id"`
}

type subjectPayload struct {
	User     *subjectUser `json:"user"`
	Author   *subjectUser `json:"author"`
	MergedAt *time.Time   `json:"merged_at"`
	State    string       `json:"state"`
	Merged   bool         `json:"merged"`
	Draft    bool         `json:"draft"`
}

// Subject requests only the path of subjectURL through the configured client,
// so the token is never sent to a host named by a notification. Reading draft
// from the pull request payload was implemented as part of PLAN-0001.
func (c *Client) Subject(ctx context.Context, subjectURL string) (Subject, error) {
	err := c.ready()
	if err != nil {
		return Subject{}, err
	}

	parsed, err := url.Parse(subjectURL)
	if err != nil || strings.Trim(parsed.Path, "/") == "" {
		return Subject{}, fmt.Errorf("%w: %q is not a subject URL", ErrSubjectUnavailable, subjectURL)
	}

	req, err := c.api.NewRequest(ctx, http.MethodGet, strings.TrimLeft(parsed.EscapedPath(), "/"), nil)
	if err != nil {
		return Subject{}, fmt.Errorf("github: fetch subject %s: %w", parsed.Path, err)
	}

	var payload subjectPayload

	_, err = c.api.Do(req, &payload)
	if err != nil {
		if isPermanent(err) {
			return Subject{}, fmt.Errorf("%w: %s", ErrSubjectUnavailable, parsed.Path)
		}

		return Subject{}, fmt.Errorf("github: fetch subject %s: %w", parsed.Path, err)
	}

	subject := Subject{
		State:  payload.State,
		Merged: payload.Merged || payload.MergedAt != nil,
		Draft:  payload.Draft,
	}
	if author := cmp.Or(payload.User, payload.Author); author != nil && author.ID != 0 {
		subject.Author = &User{ID: author.ID, Login: author.Login, AvatarURL: author.AvatarURL}
	}

	return subject, nil
}
