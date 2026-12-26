package github

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	gh "github.com/google/go-github/v93/github"
)

// ErrTokenNotSet means the GitHub client has no GITHUB_TOKEN.
var ErrTokenNotSet = errors.New("github: GITHUB_TOKEN is not set in .env")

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

// ErrSubjectUnavailable means the subject was deleted or the token may not
// read it, such as a private repository without the repo scope.
var ErrSubjectUnavailable = errors.New("github: subject is unavailable")

// ErrNotRepositoryName means a repository full name is not owner/name.
var ErrNotRepositoryName = errors.New("github: not an owner/name repository")

const (
	// requestTimeout is how long one GitHub HTTP request may take.
	requestTimeout = 30 * time.Second
	// notificationsPerPage is GitHub's maximum notifications page size.
	notificationsPerPage = 50
)

// Notification is one GitHub notification thread as the API returns it.
type Notification struct {
	UpdatedAt      time.Time `json:"updatedAt"`
	ID             string    `json:"id"`
	Reason         string    `json:"reason"`
	SubjectTitle   string    `json:"subjectTitle"`
	SubjectType    string    `json:"subjectType"`
	SubjectURL     string    `json:"subjectUrl"`
	HTMLURL        string    `json:"htmlUrl"`
	Repository     string    `json:"repository"`
	RepositoryURL  string    `json:"repositoryUrl"`
	OwnerAvatarURL string    `json:"ownerAvatarUrl"`
	Unread         bool      `json:"unread"`
	Private        bool      `json:"private"`
}

// User is a GitHub account identified by ID, login, and avatar.
type User struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatarUrl"`
	ID        int64  `json:"id"`
}

// NotificationHead is the newest unread thread and GitHub's unread count when
// the list response reports it.
type NotificationHead struct {
	Newest     *Notification
	Total      int
	TotalKnown bool
}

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

type mergeRequest struct {
	Method string `json:"merge_method"`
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

// Client calls the GitHub API with a personal access token.
type Client struct {
	nextWrite  time.Time
	err        error
	api        *gh.Client
	token      string
	baseURL    string
	writePause time.Duration
	writes     sync.Mutex
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL points the client at a GitHub API base URL, such as a test server.
func WithBaseURL(url string) Option {
	return func(c *Client) {
		c.baseURL = url
	}
}

// WithWritePause sets the gap left between mutating requests, because GitHub
// asks clients to send about one of them per second.
func WithWritePause(pause time.Duration) Option {
	return func(c *Client) {
		c.writePause = pause
	}
}

// NewClient builds a GitHub client. An empty token leaves the client unusable
// until a request reports that GITHUB_TOKEN is not set.
func NewClient(token string, opts ...Option) *Client {
	client := &Client{token: token, writePause: time.Second}
	for _, opt := range opts {
		opt(client)
	}

	if strings.TrimSpace(token) == "" {
		return client
	}

	ghOpts := []gh.ClientOptionsFunc{
		gh.WithAuthToken(token),
		gh.WithTransport(tracingTransport{next: http.DefaultTransport}),
		gh.WithTimeout(requestTimeout),
	}

	if client.baseURL != "" {
		base := strings.TrimRight(client.baseURL, "/") + "/"
		ghOpts = append(ghOpts, gh.WithURLs(&base, &base))
	}

	client.api, client.err = gh.NewClient(ghOpts...)

	return client
}

// Viewer returns the GitHub account the token belongs to.
func (c *Client) Viewer(ctx context.Context) (User, error) {
	err := c.ready()
	if err != nil {
		return User{}, err
	}

	user, _, err := c.api.Users.Get(ctx, "")
	if err != nil {
		return User{}, fmt.Errorf("github: fetch the authenticated user: %w", err)
	}

	return User{ID: user.GetID(), Login: user.GetLogin(), AvatarURL: user.GetAvatarURL()}, nil
}

// NotificationsPage lists one page of unread GitHub notifications and reports
// whether another page follows.
func (c *Client) NotificationsPage(ctx context.Context, page int) ([]Notification, bool, error) {
	err := c.ready()
	if err != nil {
		return nil, false, err
	}

	opts := &gh.NotificationListOptions{Page: page, PerPage: notificationsPerPage}

	items, resp, err := c.api.Activity.ListNotifications(ctx, opts)
	if err != nil {
		return nil, false, fmt.Errorf("github: fetch notifications page %d: %w", page, err)
	}

	out := make([]Notification, len(items))
	for i, item := range items {
		out[i] = toNotification(item)
	}

	hasNext := resp != nil && resp.NextPage != 0

	return out, hasNext, nil
}

// InboxPage lists the threads that are not marked done, read ones included.
func (c *Client) InboxPage(ctx context.Context, page int) ([]Notification, bool, error) {
	err := c.ready()
	if err != nil {
		return nil, false, err
	}

	// go-github has no option for is_done yet...
	path := fmt.Sprintf("notifications?all=true&is_done=false&per_page=%d&page=%d", notificationsPerPage, page)

	req, err := c.api.NewRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, false, fmt.Errorf("github: fetch inbox page %d: %w", page, err)
	}

	var items []*gh.Notification

	resp, err := c.api.Do(req, &items)
	if err != nil {
		return nil, false, fmt.Errorf("github: fetch inbox page %d: %w", page, err)
	}

	out := make([]Notification, len(items))
	for i, item := range items {
		out[i] = toNotification(item)
	}

	return out, resp.NextPage != 0, nil
}

// NotificationPages yields unread GitHub notification pages in order until
// there are no more pages, a page is empty, or the caller breaks.
func (c *Client) NotificationPages(ctx context.Context) iter.Seq2[[]Notification, error] {
	return iterPages(ctx, c.NotificationsPage)
}

// InboxPages yields GitHub inbox pages, including read threads not marked
// done, in order until there are no more pages, a page is empty, or the caller
// breaks.
func (c *Client) InboxPages(ctx context.Context) iter.Seq2[[]Notification, error] {
	return iterPages(ctx, c.InboxPage)
}

func iterPages(
	ctx context.Context,
	fetch func(context.Context, int) ([]Notification, bool, error),
) iter.Seq2[[]Notification, error] {
	return func(yield func([]Notification, error) bool) {
		for page := 1; ; page++ {
			items, hasNext, err := fetch(ctx, page)
			if err != nil {
				yield(nil, err)

				return
			}

			if len(items) == 0 || !yield(items, nil) || !hasNext {
				return
			}
		}
	}
}

// NotificationsHead returns the newest unread thread and GitHub's unread count
// when the list response reports it.
func (c *Client) NotificationsHead(ctx context.Context) (NotificationHead, error) {
	err := c.ready()
	if err != nil {
		return NotificationHead{}, err
	}

	opts := &gh.NotificationListOptions{Page: 1, PerPage: 1}

	items, resp, err := c.api.Activity.ListNotifications(ctx, opts)
	if err != nil {
		return NotificationHead{}, fmt.Errorf("github: fetch notifications head: %w", err)
	}

	if len(items) == 0 {
		return NotificationHead{TotalKnown: true}, nil
	}

	newest := toNotification(items[0])
	head := NotificationHead{Newest: &newest}

	if resp != nil && resp.LastPage > 0 {
		head.Total = resp.LastPage
		head.TotalKnown = true

		return head, nil
	}

	if resp == nil || resp.NextPage == 0 {
		head.Total = len(items)
		head.TotalKnown = true
	}

	return head, nil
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

// ThreadUnread reports whether the thread has activity the user hasn't seen.
func (c *Client) ThreadUnread(ctx context.Context, id string) (bool, error) {
	err := c.ready()
	if err != nil {
		return false, err
	}

	thread, _, err := c.api.Activity.GetThread(ctx, id)
	if err != nil {
		return false, fmt.Errorf("github: fetch thread %s: %w", id, err)
	}

	return thread.GetUnread(), nil
}

// MarkThreadDone removes the thread from the inbox. A thread that is already
// gone counts as done.
func (c *Client) MarkThreadDone(ctx context.Context, id string) error {
	err := c.ready()
	if err != nil {
		return err
	}

	err = c.write(ctx, func() error {
		_, err = c.api.Activity.MarkThreadDone(ctx, id)
		if err != nil {
			return fmt.Errorf("github: mark thread %s done: %w", id, err)
		}

		return nil
	})
	if err != nil && !isNotFound(err) {
		return fmt.Errorf("github: mark thread %s done: %w", id, err)
	}

	return nil
}

// IgnoreRepository stops every notification from the repository, mentions
// included.
func (c *Client) IgnoreRepository(ctx context.Context, fullName string) error {
	owner, repo, err := c.repository(fullName)
	if err != nil {
		return err
	}

	err = c.write(ctx, func() error {
		_, _, err = c.api.Activity.SetRepositorySubscription(ctx, owner, repo, &gh.Subscription{Ignored: new(true)})
		if err != nil {
			return fmt.Errorf("github: ignore %s: %w", fullName, err)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("github: ignore %s: %w", fullName, err)
	}

	return nil
}

func (c *Client) ready() error {
	if c.api != nil {
		return nil
	}

	if c.err != nil {
		return fmt.Errorf("github: %w", c.err)
	}

	return ErrTokenNotSet
}

func (c *Client) repository(fullName string) (string, string, error) {
	err := c.ready()
	if err != nil {
		return "", "", err
	}

	owner, repo, ok := strings.Cut(fullName, "/")
	if !ok || owner == "" || repo == "" {
		return "", "", fmt.Errorf("%w: %q", ErrNotRepositoryName, fullName)
	}

	return owner, repo, nil
}

func (c *Client) write(ctx context.Context, send func() error) error {
	c.writes.Lock()
	defer c.writes.Unlock()

	if wait := time.Until(c.nextWrite); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()

		select {
		case <-ctx.Done():
			return fmt.Errorf("github: wait to write: %w", ctx.Err())
		case <-timer.C:
		}
	}

	defer func() { c.nextWrite = time.Now().Add(c.writePause) }()

	return send()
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

func toNotification(item *gh.Notification) Notification {
	repo := item.GetRepository()

	return Notification{
		ID:           item.GetID(),
		Reason:       item.GetReason(),
		Unread:       item.GetUnread(),
		UpdatedAt:    item.GetUpdatedAt().Time,
		SubjectTitle: item.GetSubject().GetTitle(),
		SubjectType:  item.GetSubject().GetType(),
		SubjectURL:   item.GetSubject().GetURL(),
		HTMLURL: subjectHTMLURL(
			repo.GetFullName(),
			repo.GetHTMLURL(),
			item.GetSubject().GetType(),
			item.GetSubject().URL,
		),
		Repository:     repo.GetFullName(),
		RepositoryURL:  repo.GetHTMLURL(),
		OwnerAvatarURL: repo.GetOwner().GetAvatarURL(),
		Private:        repo.GetPrivate(),
	}
}

func subjectHTMLURL(repoFullName, repoHTMLURL, subjectType string, apiURL *string) string {
	if apiURL != nil && *apiURL != "" {
		prefix := "https://api.github.com/repos/" + repoFullName
		if subpath, ok := strings.CutPrefix(*apiURL, prefix); ok {
			switch {
			case strings.HasPrefix(subpath, "/pulls/"):
				return repoHTMLURL + "/pull/" + strings.TrimPrefix(subpath, "/pulls/")
			case strings.HasPrefix(subpath, "/issues/"):
				return repoHTMLURL + subpath
			case strings.HasPrefix(subpath, "/commits/"):
				return repoHTMLURL + "/commit/" + strings.TrimPrefix(subpath, "/commits/")
			case strings.HasPrefix(subpath, "/discussions/"):
				return repoHTMLURL + subpath
			case strings.HasPrefix(subpath, "/releases/"):
				return repoHTMLURL + "/releases"
			}
		}
	}

	switch subjectType {
	case "CheckSuite":
		return repoHTMLURL + "/actions"
	case "Discussion":
		return repoHTMLURL + "/discussions"
	case "Release":
		return repoHTMLURL + "/releases"
	case "RepositoryVulnerabilityAlert", "RepositoryDependabotAlertsThread":
		return repoHTMLURL + "/security/dependabot"
	default:
		return repoHTMLURL
	}
}
