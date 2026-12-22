package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	gh "github.com/google/go-github/v93/github"
)

type Notification struct {
	ID             string    `json:"id"`
	Reason         string    `json:"reason"`
	Unread         bool      `json:"unread"`
	UpdatedAt      time.Time `json:"updatedAt"`
	SubjectTitle   string    `json:"subjectTitle"`
	SubjectType    string    `json:"subjectType"`
	HTMLURL        string    `json:"htmlUrl"`
	Repository     string    `json:"repository"`
	RepositoryURL  string    `json:"repositoryUrl"`
	OwnerAvatarURL string    `json:"ownerAvatarUrl"`
	Private        bool      `json:"private"`
}

type Client struct {
	token   string
	baseURL string
	api     *gh.Client
	err     error
}

type Option func(*Client)

func WithBaseURL(url string) Option {
	return func(c *Client) {
		c.baseURL = url
	}
}

func NewClient(token string, opts ...Option) *Client {
	c := &Client{token: token}
	for _, opt := range opts {
		opt(c)
	}
	if strings.TrimSpace(token) == "" {
		return c
	}

	ghOpts := []gh.ClientOptionsFunc{
		gh.WithAuthToken(token),
		gh.WithTransport(tracingTransport{next: http.DefaultTransport}),
		gh.WithTimeout(30 * time.Second),
	}
	if c.baseURL != "" {
		base := strings.TrimRight(c.baseURL, "/") + "/"
		ghOpts = append(ghOpts, gh.WithURLs(&base, &base))
	}

	c.api, c.err = gh.NewClient(ghOpts...)

	return c
}

func (c *Client) ready() error {
	if c.api != nil {
		return nil
	}
	if c.err != nil {
		return fmt.Errorf("github: %w", c.err)
	}
	return errors.New("github: GITHUB_TOKEN is not set in .env")
}

func (c *Client) NotificationsPage(ctx context.Context, page int) ([]Notification, bool, error) {
	if err := c.ready(); err != nil {
		return nil, false, err
	}

	opts := &gh.NotificationListOptions{ListOptions: gh.ListOptions{Page: page, PerPage: 50}}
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

func (c *Client) NotificationsHead(ctx context.Context) (int, bool, *Notification, error) {
	if err := c.ready(); err != nil {
		return 0, false, nil, err
	}

	opts := &gh.NotificationListOptions{ListOptions: gh.ListOptions{Page: 1, PerPage: 1}}
	items, resp, err := c.api.Activity.ListNotifications(ctx, opts)
	if err != nil {
		return 0, false, nil, fmt.Errorf("github: fetch notifications head: %w", err)
	}

	if len(items) == 0 {
		return 0, true, nil, nil
	}

	newest := toNotification(items[0])
	if resp != nil && resp.LastPage > 0 {
		return resp.LastPage, true, &newest, nil
	}
	if resp == nil || resp.NextPage == 0 {
		return len(items), true, &newest, nil
	}

	return 0, false, &newest, nil
}

func toNotification(item *gh.Notification) Notification {
	repo := item.GetRepository()

	return Notification{
		ID:             item.GetID(),
		Reason:         item.GetReason(),
		Unread:         item.GetUnread(),
		UpdatedAt:      item.GetUpdatedAt().Time,
		SubjectTitle:   item.GetSubject().GetTitle(),
		SubjectType:    item.GetSubject().GetType(),
		HTMLURL:        subjectHTMLURL(repo.GetFullName(), repo.GetHTMLURL(), item.GetSubject().GetType(), item.GetSubject().URL),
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
