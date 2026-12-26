package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"go.opentelemetry.io/otel"

	"go.laravel.com/model"

	"app/github"
	"app/metrics"
	"app/models"
	"app/services"
)

var (
	errNotificationNotFound = errors.New("notification not found")
	errNotMergeable         = errors.New("pull request is not mergeable")
	errNotOpen              = errors.New("pull request is no longer open or is a draft")
)

// MergeError names the pull request GitHub or the stored row refused, so the
// handler can flash which merge stopped. Was implemented as part of PLAN-0001.
type MergeError struct {
	Err        error
	Repository string
	Title      string
}

// Error names the pull request and the reason the merge failed.
func (e *MergeError) Error() string {
	return fmt.Sprintf("%s (%s) could not be merged: %v", e.Title, e.Repository, e.Err)
}

// Unwrap returns the underlying merge failure.
func (e *MergeError) Unwrap() error { return e.Err }

// MergePullRequests merges each distinct open pull request in the given
// notifications, then dismisses every notification for that pull request.
// It stops at the first failure so later pull requests stay in the list.
// Was implemented as part of PLAN-0001.
func MergePullRequests(ctx context.Context, notificationIDs []string) error {
	notifications, err := model.Query[models.Notification]().
		Scope(models.Visible).
		WhereIn("id", notificationIDs).
		Get(ctx)
	if err != nil {
		return fmt.Errorf("load notifications to merge: %w", err)
	}

	byID := make(map[string]models.Notification, len(notifications))
	for _, notification := range notifications {
		byID[notification.ID] = notification
	}

	var pullRequests []models.Notification

	seen := map[string]bool{}

	for _, id := range notificationIDs {
		notification, ok := byID[id]
		if !ok {
			return &MergeError{Title: "Pull request", Repository: "unknown", Err: errNotificationNotFound}
		}

		if !mergeable(notification) {
			return mergeFailed(notification, errNotMergeable)
		}

		if seen[*notification.SubjectURL] {
			continue
		}

		seen[*notification.SubjectURL] = true

		pullRequests = append(pullRequests, notification)
	}

	gh := services.From(ctx).GitHub
	dismissedAny := false

	for _, notification := range pullRequests {
		dismissed, err := mergeAndDismiss(ctx, gh, notification)
		if dismissed {
			dismissedAny = true
		}

		if err != nil {
			if dismissedAny {
				return errors.Join(err, announceDismissal(ctx))
			}

			return err
		}
	}

	if dismissedAny {
		return announceDismissal(ctx)
	}

	return nil
}

// mergeAndDismiss re-checks the pull request on GitHub, merges it, and
// dismisses every notification for that subject only after GitHub reports it
// merged. Was implemented as part of PLAN-0001.
func mergeAndDismiss(ctx context.Context, gh *github.Client, notification models.Notification) (bool, error) {
	subject, err := gh.Subject(ctx, *notification.SubjectURL)
	if err != nil {
		return false, mergeFailed(notification, err)
	}

	mergedByGitaway := false

	if !subject.Merged {
		if subject.State != models.StateOpen || subject.Draft {
			return false, mergeFailed(notification, errNotOpen)
		}

		err = gh.MergePullRequest(ctx, *notification.SubjectURL)
		if err != nil && !errors.Is(err, github.ErrAlreadyMerged) {
			return false, mergeFailed(notification, err)
		}

		mergedByGitaway = err == nil

		subject, err = gh.Subject(ctx, *notification.SubjectURL)
		if err != nil {
			return false, mergeFailed(notification, err)
		}

		if !subject.Merged {
			return false, mergeFailed(notification, github.ErrNotMerged)
		}
	}

	if mergedByGitaway {
		prMetrics, metricErr := metrics.NewPullRequests(otel.GetMeterProvider())
		if metricErr != nil {
			slog.WarnContext(ctx, "failed to create pull request metrics", "error", metricErr)
		} else {
			prMetrics.RecordMerged(ctx)
		}
	}

	dismissed, err := Dismiss(ctx, model.Query[models.Notification]().
		Scope(models.ForSubjectURL[models.Notification](*notification.SubjectURL)).
		Scope(models.ForRepository[models.Notification](notification.Repository)))
	if err != nil {
		return false, fmt.Errorf("dismiss merged pull request: %w", err)
	}

	return dismissed > 0, nil
}

// mergeable reports whether the stored row is an open, non-draft pull request
// with a subject URL. Was implemented as part of PLAN-0001.
func mergeable(notification models.Notification) bool {
	return notification.SubjectType == models.SubjectPullRequest &&
		notification.SubjectState != nil && *notification.SubjectState == models.StateOpen &&
		notification.Draft != nil && !*notification.Draft &&
		notification.SubjectURL != nil && *notification.SubjectURL != ""
}

func mergeFailed(notification models.Notification, err error) error {
	return &MergeError{Repository: notification.Repository, Title: notification.SubjectTitle, Err: err}
}
