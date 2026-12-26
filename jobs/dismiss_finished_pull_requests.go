package jobs

import (
	"context"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/queue"

	"app/github"
	"app/models"
	"app/services"
)

const (
	// cleanupTimeout is how long a cleanup job may run.
	cleanupTimeout = 5 * time.Minute
	// cleanupUniqueFor is how long overlapping cleanup jobs stay unique.
	cleanupUniqueFor = 10 * time.Minute
)

// DismissFinishedPullRequests carries the rules that were on at dispatch only
// to tell jobs apart, so enabling a second rule while the first one's job runs
// isn't dropped as a duplicate.
type DismissFinishedPullRequests struct {
	Merged bool
	Closed bool
}

// JobOptions times the job out at five minutes and treats overlapping runs as
// the same job for ten minutes.
func (DismissFinishedPullRequests) JobOptions() queue.Options {
	return queue.Options{Timeout: cleanupTimeout, UniqueFor: cleanupUniqueFor}
}

// UniqueID distinguishes jobs by the merged and closed rules that were on at
// dispatch.
func (j DismissFinishedPullRequests) UniqueID() string {
	return fmt.Sprintf("merged:%t,closed:%t", j.Merged, j.Closed)
}

// Handle applies the merged and closed rules to pull requests that are already
// in the list, because GitHub doesn't always report a merge as new activity on
// the thread, and to read ones that are still in GitHub's inbox.
func (DismissFinishedPullRequests) Handle(ctx context.Context) error {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}

	if !settings.DismissMergedPullRequests && !settings.DismissClosedPullRequests {
		return nil
	}

	gh := services.From(ctx).GitHub

	return cleanupFinishedPullRequests(ctx, gh, settings, jobCleanup{gh: gh})
}

// finishedPullRequests returns the IDs of the notifications whose pull request
// a rule in settings dismisses in its current state.
func finishedPullRequests(
	ctx context.Context,
	gh *github.Client,
	settings models.Settings,
	notifications []models.Notification,
) ([]string, error) {
	candidates := slices.DeleteFunc(notifications, func(notification models.Notification) bool {
		return notification.SubjectType != models.SubjectPullRequest ||
			notification.SubjectURL == nil ||
			notification.IsDirectRequest()
	})

	found, err := LookUpSubjects(ctx, gh, candidates)
	if err != nil {
		return nil, err
	}

	var finished []string

	for _, l := range found {
		if l.Done && dismissesPullRequest(settings, l.Notification, l.Subject) {
			finished = append(finished, l.Notification.ID)
		}
	}

	return finished, nil
}
