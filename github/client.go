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
	token string
	api   *gh.Client
	err   error
}

func NewClient(token string) *Client {
	c := &Client{token: token}
	if strings.TrimSpace(token) == "" {
		return c
	}

	c.api, c.err = gh.NewClient(
		gh.WithAuthToken(token),
		gh.WithTransport(tracingTransport{next: http.DefaultTransport}),
		gh.WithTimeout(30*time.Second),
	)

	return c
}

func (c *Client) Notifications(ctx context.Context) ([]Notification, error) {
	if c.api == nil {
		if c.err != nil {
			return nil, fmt.Errorf("github: %w", c.err)
		}

		return nil, errors.New("github: GITHUB_TOKEN is not set in .env")
	}

	all := []Notification{}
	opts := &gh.NotificationListOptions{ListOptions: gh.ListOptions{PerPage: 50}}

	for item, err := range c.api.Activity.ListNotificationsIter(ctx, opts) {
		if err != nil {
			return nil, fmt.Errorf("github: fetch notifications: %w", err)
		}

		all = append(all, toNotification(item))
	}

	return all, nil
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
