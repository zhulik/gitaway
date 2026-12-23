package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	// SubjectPullRequest is GitHub's subject type for a pull request thread.
	SubjectPullRequest = "PullRequest"
	// SubjectIssue is GitHub's subject type for an issue thread.
	SubjectIssue = "Issue"
	// SubjectCommit is GitHub's subject type for a commit thread.
	SubjectCommit = "Commit"
	// SubjectRelease is GitHub's subject type for a release thread.
	SubjectRelease = "Release"

	// StateOpen is the stored subject state of an open pull request or issue.
	StateOpen = "open"
	// StateClosed is the stored subject state of a closed pull request or issue.
	StateClosed = "closed"
	// StateMerged is the stored subject state of a merged pull request.
	StateMerged = "merged"
)

// Notification is one GitHub notification thread stored for the inbox.
type Notification struct {
	model.Model

	ID              string     `json:"id"`
	Reason          string     `json:"reason"`
	Unread          bool       `json:"unread"`
	SubjectTitle    string     `json:"subjectTitle"`
	SubjectType     string     `json:"subjectType"`
	SubjectURL      *string    `json:"-" db:"subject_url"`
	SubjectState    *string    `json:"subjectState"`
	Draft           *bool      `json:"draft"` // nil until triage looks the pull request up. Was implemented as part of PLAN-0001.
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

// Dismissed matches notifications the user has marked as done.
func Dismissed[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereNotNull[T]("dismissed_at")(q)
}

// NotDismissed matches notifications that have not been marked as done.
func NotDismissed[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereNull[T]("dismissed_at")(q)
}

// Triaged matches notifications that have been looked up.
func Triaged[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereNotNull[T]("triaged_at")(q)
}

// NotTriaged matches notifications that still need a lookup.
func NotTriaged[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereNull[T]("triaged_at")(q)
}

// MissingDraft matches rows whose draft flag has not been looked up yet. Was
// implemented as part of PLAN-0001.
func MissingDraft[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereNull[T]("draft")(q)
}

// PullRequest matches notifications whose subject is a pull request. Was
// implemented as part of PLAN-0001.
func PullRequest[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereEq[T]("subject_type", SubjectPullRequest)(q)
}

// MissingPullRequestDraft matches pull requests that have a subject URL and
// still need a draft lookup. Was implemented as part of PLAN-0001.
func MissingPullRequestDraft[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.Scope(PullRequest[T]).Scope(HasSubjectURL[T]).Scope(MissingDraft[T])
}

// ForSubjectURL matches notifications for one GitHub subject. Was implemented
// as part of PLAN-0001.
func ForSubjectURL[T any](subjectURL string) func(*model.Builder[T]) *model.Builder[T] {
	return whereEq[T]("subject_url", subjectURL)
}

// HasSubjectURL matches notifications that store a GitHub subject URL.
func HasSubjectURL[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereNotNull[T]("subject_url")(q)
}

// MissingSubjectURL matches notifications that have no stored subject URL.
func MissingSubjectURL[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereNull[T]("subject_url")(q)
}

// Visible matches notifications that belong in the inbox.
func Visible[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.Scope(NotDismissed[T]).Scope(Triaged[T])
}

// ForRepository matches notifications from one GitHub repository.
func ForRepository[T any](repository string) func(*model.Builder[T]) *model.Builder[T] {
	return whereEq[T]("repository", repository)
}

// AwaitingTriage matches rows that were never looked up or whose thread has
// had activity since, because triaged_at holds the github_updated_at value the
// row was triaged for. Pull requests from before draft was stored are looked
// up again so Merge can tell a draft from an open pull request. The draft
// lookup was implemented as part of PLAN-0001.
func AwaitingTriage[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.Scope(NotDismissed[T]).WhereGroup(func(q *model.Builder[T]) *model.Builder[T] {
		return q.WhereRaw("triaged_at is null or triaged_at <> github_updated_at").
			OrWhereGroup(func(q *model.Builder[T]) *model.Builder[T] {
				return q.Scope(MissingPullRequestDraft[T])
			})
	})
}
