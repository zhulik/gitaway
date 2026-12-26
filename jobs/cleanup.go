package jobs

import (
	"context"
	"fmt"

	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/github"
	"app/models"
)

// CleanupSink defines methods for cleanup actions. Added as part of PLAN-0006.
type CleanupSink interface {
	Dismiss(ctx context.Context, ids []string) error
	MarkDone(ctx context.Context, ids []string) error
}

type jobCleanup struct {
	gh *github.Client
}

func (jobCleanup) Dismiss(ctx context.Context, ids []string) error {
	err := actions.DismissNotifications(ctx, ids)
	if err != nil {
		return fmt.Errorf("dismiss notifications: %w", err)
	}

	return nil
}

func (c jobCleanup) MarkDone(ctx context.Context, ids []string) error {
	_, err := MarkReadThreadsDone(ctx, c.gh, ids)
	if err != nil {
		return fmt.Errorf("mark read threads done: %w", err)
	}

	return nil
}

// DispatchCleanup queues the jobs behind the cleanup settings that are on.
func DispatchCleanup(ctx context.Context) error {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}

	if settings.DismissMergedPullRequests || settings.DismissClosedPullRequests {
		_, err := queue.Dispatch(ctx, DismissFinishedPullRequests{
			Merged: settings.DismissMergedPullRequests,
			Closed: settings.DismissClosedPullRequests,
		})
		if err != nil {
			return fmt.Errorf("dispatch finished pull request cleanup: %w", err)
		}
	}

	if settings.DismissReadNotifications {
		_, err := queue.Dispatch(ctx, DismissReadNotifications{})
		if err != nil {
			return fmt.Errorf("dispatch read notification cleanup: %w", err)
		}
	}

	return nil
}

// RunCleanup runs enabled cleanup rules. Added as part of PLAN-0006.
func RunCleanup(ctx context.Context, gh *github.Client, settings models.Settings, sink CleanupSink) error {
	if settings.DismissMergedPullRequests || settings.DismissClosedPullRequests {
		err := cleanupFinishedPullRequests(ctx, gh, settings, sink)
		if err != nil {
			return err
		}
	}

	if settings.DismissReadNotifications {
		return cleanupReadNotifications(ctx, gh, sink)
	}

	return nil
}

func cleanupFinishedPullRequests(
	ctx context.Context,
	gh *github.Client,
	settings models.Settings,
	sink CleanupSink,
) error {
	pullRequests, err := model.Query[models.Notification]().
		Scope(models.Visible).
		WhereEq("subject_type", models.SubjectPullRequest).
		Scope(models.HasSubjectURL).
		OrderByDesc("github_updated_at").
		Get(ctx)
	if err != nil {
		return fmt.Errorf("list pull requests to clean up: %w", err)
	}

	finished, err := finishedPullRequests(ctx, gh, settings, pullRequests)
	if err != nil {
		return err
	}

	err = sink.Dismiss(ctx, finished)
	if err != nil {
		return fmt.Errorf("dismiss finished pull requests: %w", err)
	}

	if settings.DismissReadNotifications {
		return nil
	}

	threads, err := readThreads(ctx, gh)
	if err != nil {
		return err
	}

	finished, err = finishedPullRequests(ctx, gh, settings, ToNotificationModels(threads))
	if err != nil {
		return err
	}

	err = sink.MarkDone(ctx, finished)
	if err != nil {
		return fmt.Errorf("mark finished pull requests done: %w", err)
	}

	return nil
}

func cleanupReadNotifications(ctx context.Context, gh *github.Client, sink CleanupSink) error {
	threads, err := readThreads(ctx, gh)
	if err != nil {
		return err
	}

	ids := make([]string, len(threads))
	for i, thread := range threads {
		ids[i] = thread.ID
	}

	err = sink.MarkDone(ctx, ids)
	if err != nil {
		return fmt.Errorf("mark read notifications done: %w", err)
	}

	return nil
}
