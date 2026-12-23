package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	gh "github.com/google/go-github/v93/github"
)

// ErrTokenNotSet means the GitHub client has no GITHUB_TOKEN.
var ErrTokenNotSet = errors.New("github: GITHUB_TOKEN is not set in .env")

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

// NotificationHead is the newest unread thread and GitHub's unread count when
// the list response reports it.
type NotificationHead struct {
	Newest     *Notification
	Total      int
	TotalKnown bool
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

func (c *Client) ready() error {
	if c.api != nil {
		return nil
	}

	if c.err != nil {
		return fmt.Errorf("github: %w", c.err)
	}

	return ErrTokenNotSet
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
