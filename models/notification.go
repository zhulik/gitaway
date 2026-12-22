package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	SubjectPullRequest = "PullRequest"
	SubjectIssue       = "Issue"
	SubjectCommit      = "Commit"
	SubjectRelease     = "Release"

	StateOpen   = "open"
	StateClosed = "closed"
	StateMerged = "merged"
)

type Notification struct {
	model.Model

	ID              string     `json:"id"`
	Reason          string     `json:"reason"`
	Unread          bool       `json:"unread"`
	SubjectTitle    string     `json:"subjectTitle"`
	SubjectType     string     `json:"subjectType"`
	SubjectURL      *string    `json:"-" db:"subject_url"`
	SubjectState    *string    `json:"subjectState"`
	HTMLURL         string     `json:"htmlUrl" db:"html_url"`
	Repository      string     `json:"repository"`
	RepositoryURL   string     `json:"repositoryUrl" db:"repository_url"`
	OwnerAvatarURL  string     `json:"ownerAvatarUrl" db:"owner_avatar_url"`
	Private         bool       `json:"private"`
	AuthorID        *int64     `json:"authorId"`
	AuthorLogin     *string    `json:"authorLogin"`
	AuthorAvatarURL *string    `json:"authorAvatarUrl" db:"author_avatar_url"`
	GitHubUpdatedAt time.Time  `json:"updatedAt" db:"github_updated_at"`
	TriagedAt       *time.Time `json:"-"`
	DismissedAt     *time.Time `json:"-"`
	DoneAttempts    int16      `json:"-"`
	CreatedAt       time.Time  `json:"-"`
	UpdatedAt       time.Time  `json:"-"`
}

// HasAuthor reports whether GitHub exposes who opened the subject, which it
// does not for CI runs, discussions, security alerts and invitations.
func (n Notification) HasAuthor() bool {
	switch n.SubjectType {
	case SubjectPullRequest, SubjectIssue, SubjectCommit, SubjectRelease:
		return n.SubjectURL != nil
	default:
		return false
	}
}

// IsDirectRequest reports whether the notification asks something of the user
// personally, so it survives the merged pull request rule.
func (n Notification) IsDirectRequest() bool {
	switch n.Reason {
	case "mention", "team_mention", "assign", "review_requested":
		return true
	default:
		return false
	}
}

func Visible(q *model.Builder[Notification]) *model.Builder[Notification] {
	return q.WhereNull("dismissed_at").WhereNotNull("triaged_at")
}

func Dismissed(q *model.Builder[Notification]) *model.Builder[Notification] {
	return q.WhereNotNull("dismissed_at")
}

// AwaitingTriage matches rows that were never looked up or whose thread has
// had activity since, because triaged_at holds the github_updated_at value the
// row was triaged for.
func AwaitingTriage(q *model.Builder[Notification]) *model.Builder[Notification] {
	return q.WhereNull("dismissed_at").
		WhereRaw("triaged_at is null or triaged_at <> github_updated_at")
}
