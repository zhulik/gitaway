package models

import (
	"slices"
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

	// MaxNotificationIDs is the largest notification ID list a request may send.
	MaxNotificationIDs = 5000
)

// Notification is one GitHub notification thread stored for the inbox.
type Notification struct {
	model.Model

	UpdatedAt       time.Time  `json:"-"`
	CreatedAt       time.Time  `json:"-"`
	GitHubUpdatedAt time.Time  `db:"github_updated_at" json:"updatedAt"`
	AuthorID        *int64     `json:"authorId"`
	DismissedAt     *time.Time `json:"-"`
	TriagedAt       *time.Time `json:"-"`
	SubjectURL      *string    `db:"subject_url"       json:"-"`
	SubjectState    *string    `json:"subjectState"`
	Draft           *bool      `json:"draft"`
	AuthorAvatarURL *string    `db:"author_avatar_url" json:"authorAvatarUrl"`
	AuthorLogin     *string    `json:"authorLogin"`
	SubjectType     string     `json:"subjectType"`
	OwnerAvatarURL  string     `db:"owner_avatar_url"  json:"ownerAvatarUrl"`
	RepositoryURL   string     `db:"repository_url"    json:"repositoryUrl"`
	Repository      string     `json:"repository"`
	HTMLURL         string     `db:"html_url"          json:"htmlUrl"`
	SubjectTitle    string     `json:"subjectTitle"`
	Reason          string     `json:"reason"`
	ID              string     `json:"id"`
	DoneAttempts    int16      `json:"-"`
	Private         bool       `json:"private"`
	Unread          bool       `json:"unread"`
}

var authorSubjects = []string{
	SubjectPullRequest,
	SubjectIssue,
	SubjectCommit,
	SubjectRelease,
}

// HasAuthor reports whether GitHub exposes who opened the subject, which it
// does not for CI runs, discussions, security alerts and invitations.
func (n Notification) HasAuthor() bool {
	return slices.Contains(authorSubjects, n.SubjectType) && n.SubjectURL != nil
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
	return q.WhereNotNull("dismissed_at")
}

// NotDismissed matches notifications that have not been marked as done.
func NotDismissed[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.WhereNull("dismissed_at")
}

// Triaged matches notifications that have been looked up.
func Triaged[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.WhereNotNull("triaged_at")
}

// NotTriaged matches notifications that still need a lookup.
func NotTriaged[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.WhereNull("triaged_at")
}

// MissingDraft matches rows whose draft flag has not been looked up yet. Was
// implemented as part of PLAN-0001.
func MissingDraft[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.WhereNull("draft")
}

// PullRequest matches notifications whose subject is a pull request. Was
// implemented as part of PLAN-0001.
func PullRequest[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.WhereEq("subject_type", SubjectPullRequest)
}

// MissingPullRequestDraft matches pull requests that have a subject URL and
// still need a draft lookup. Was implemented as part of PLAN-0001.
func MissingPullRequestDraft[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.Scope(PullRequest[T]).Scope(HasSubjectURL[T]).Scope(MissingDraft[T])
}

// ForSubjectURL matches notifications for one GitHub subject. Was implemented
// as part of PLAN-0001.
func ForSubjectURL[T any](subjectURL string) func(*model.Builder[T]) *model.Builder[T] {
	return func(q *model.Builder[T]) *model.Builder[T] {
		return q.WhereEq("subject_url", subjectURL)
	}
}

// HasSubjectURL matches notifications that store a GitHub subject URL.
func HasSubjectURL[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.WhereNotNull("subject_url")
}

// MissingSubjectURL matches notifications that have no stored subject URL.
func MissingSubjectURL[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.WhereNull("subject_url")
}

// AuthorSubject matches notifications whose subject type has an author on GitHub.
func AuthorSubject[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.WhereIn("subject_type", authorSubjects)
}

// MissingAuthorSubjectURL matches untriaged author-bearing notifications that
// have no stored subject URL.
func MissingAuthorSubjectURL[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.Scope(NotTriaged[T]).Scope(MissingSubjectURL[T]).Scope(AuthorSubject[T])
}

// Visible matches notifications that belong in the inbox.
func Visible[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.Scope(NotDismissed[T]).Scope(Triaged[T])
}

// ForRepository matches notifications from one GitHub repository.
func ForRepository[T any](repository string) func(*model.Builder[T]) *model.Builder[T] {
	return func(q *model.Builder[T]) *model.Builder[T] {
		return q.WhereEq("repository", repository)
	}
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
