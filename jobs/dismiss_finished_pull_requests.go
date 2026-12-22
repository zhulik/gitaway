package jobs

import (
	"context"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/github"
	"app/models"
	"app/services"
)

// DismissFinishedPullRequests carries the rules that were on at dispatch only
// to tell jobs apart, so enabling a second rule while the first one's job runs
// isn't dropped as a duplicate.
type DismissFinishedPullRequests struct {
	Merged bool
	Closed bool
}

func (DismissFinishedPullRequests) JobOptions() queue.Options {
	return queue.Options{Timeout: 5 * time.Minute, UniqueFor: 10 * time.Minute}
}

func (j DismissFinishedPullRequests) UniqueID() string {
	return fmt.Sprintf("merged:%t,closed:%t", j.Merged, j.Closed)
}

// Handle applies the merged and closed rules to pull requests that are already
// in the list, because GitHub doesn't always report a merge as new activity on
// the thread, and to read ones that are still in GitHub's inbox.
func (DismissFinishedPullRequests) Handle(ctx context.Context) error {
	settings, err := models.CurrentSettings(ctx)
	if err != nil || !settings.DismissMergedPullRequests && !settings.DismissClosedPullRequests {
		return err
	}

	pullRequests, err := model.Query[models.Notification]().
		Scope(models.Visible).
		WhereEq("subject_type", models.SubjectPullRequest).
		WhereNotNull("subject_url").
		OrderByDesc("github_updated_at").
		Get(ctx)
	if err != nil {
		return err
	}

	gh := services.From(ctx).GitHub
	finished, err := finishedPullRequests(ctx, gh, settings, pullRequests)
	if err != nil {
		return err
	}
	if err := actions.DismissNotifications(ctx, finished); err != nil {
		return err
	}
	if settings.DismissReadNotifications {
		return nil
	}

	threads, err := readThreads(ctx, gh)
	if err != nil {
		return err
	}
	finished, err = finishedPullRequests(ctx, gh, settings, toNotificationModels(threads))
	if err != nil {
		return err
	}

	_, err = markReadThreadsDone(ctx, gh, finished)

	return err
}

// finishedPullRequests returns the IDs of the notifications whose pull request
// a rule in settings dismisses in its current state.
func finishedPullRequests(ctx context.Context, gh *github.Client, settings models.Settings, notifications []models.Notification) ([]string, error) {
	candidates := slices.DeleteFunc(notifications, func(notification models.Notification) bool {
		return notification.SubjectType != models.SubjectPullRequest ||
			notification.SubjectURL == nil ||
			notification.IsDirectRequest()
	})
	found, err := lookUpSubjects(ctx, gh, candidates)
	if err != nil {
		return nil, err
	}

	var finished []string
	for _, l := range found {
		if l.done && dismissesPullRequest(settings, l.notification, l.subject) {
			finished = append(finished, l.notification.ID)
		}
	}

	return finished, nil
}
