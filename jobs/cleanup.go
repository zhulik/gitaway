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

type cleanupSink interface {
	dismiss(ctx context.Context, ids []string) error
	markDone(ctx context.Context, ids []string) error
}

type jobCleanup struct {
	gh *github.Client
}

func (jobCleanup) dismiss(ctx context.Context, ids []string) error {
	err := actions.DismissNotifications(ctx, ids)
	if err != nil {
		return fmt.Errorf("dismiss notifications: %w", err)
	}

	return nil
}

func (c jobCleanup) markDone(ctx context.Context, ids []string) error {
	_, err := markReadThreadsDone(ctx, c.gh, ids)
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

func (s *syncer) cleanup(ctx context.Context) error {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}

	err = runCleanup(ctx, s.gh, settings, s)
	if err != nil {
		return err
	}

	return s.persistProgress(ctx)
}

func runCleanup(ctx context.Context, gh *github.Client, settings models.Settings, sink cleanupSink) error {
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
	sink cleanupSink,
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

	err = sink.dismiss(ctx, finished)
	if err != nil {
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

	return sink.markDone(ctx, finished)
}

func cleanupReadNotifications(ctx context.Context, gh *github.Client, sink cleanupSink) error {
	threads, err := readThreads(ctx, gh)
	if err != nil {
		return err
	}

	ids := make([]string, len(threads))
	for i, thread := range threads {
		ids[i] = thread.ID
	}

	return sink.markDone(ctx, ids)
}

func (s *syncer) dismiss(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	pending, err := model.Query[models.Notification]().
		WhereIn("id", ids).
		Scope(models.NotDismissed).
		Pluck[string](ctx, "id")
	if err != nil {
		return fmt.Errorf("list notifications to dismiss: %w", err)
	}

	dismissed, err := actions.Dismiss(ctx, model.Query[models.Notification]().WhereIn("id", pending))
	if err != nil {
		return fmt.Errorf("dismiss notifications: %w", err)
	}

	if dismissed == 0 {
		return nil
	}

	s.dismissed = true
	s.changed = true
	s.details.Dismissed = append(s.details.Dismissed, pending...)

	return nil
}

func (s *syncer) markDone(ctx context.Context, ids []string) error {
	marked, err := markReadThreadsDone(ctx, s.gh, ids)

	s.details.MarkedDone = append(s.details.MarkedDone, marked...)

	if len(marked) > 0 {
		s.changed = true
	}

	if err != nil {
		return fmt.Errorf("mark read threads done: %w", err)
	}

	return nil
}
