package jobs

import (
	"context"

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
	return actions.DismissNotifications(ctx, ids)
}

func (c jobCleanup) markDone(ctx context.Context, ids []string) error {
	_, err := markReadThreadsDone(ctx, c.gh, ids)

	return err
}

// DispatchCleanup queues the jobs behind the cleanup settings that are on.
func DispatchCleanup(ctx context.Context) error {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return err
	}

	if settings.DismissMergedPullRequests || settings.DismissClosedPullRequests {
		if _, err := queue.Dispatch(ctx, DismissFinishedPullRequests{
			Merged: settings.DismissMergedPullRequests,
			Closed: settings.DismissClosedPullRequests,
		}); err != nil {
			return err
		}
	}
	if settings.DismissReadNotifications {
		if _, err := queue.Dispatch(ctx, DismissReadNotifications{}); err != nil {
			return err
		}
	}

	return nil
}

func (s *syncer) cleanup(ctx context.Context) error {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return err
	}
	if err := runCleanup(ctx, s.gh, settings, s); err != nil {
		return err
	}

	return s.persistProgress(ctx)
}

func runCleanup(ctx context.Context, gh *github.Client, settings models.Settings, sink cleanupSink) error {
	if settings.DismissMergedPullRequests || settings.DismissClosedPullRequests {
		if err := cleanupFinishedPullRequests(ctx, gh, settings, sink); err != nil {
			return err
		}
	}
	if settings.DismissReadNotifications {
		return cleanupReadNotifications(ctx, gh, sink)
	}

	return nil
}

func cleanupFinishedPullRequests(ctx context.Context, gh *github.Client, settings models.Settings, sink cleanupSink) error {
	pullRequests, err := model.Query[models.Notification]().
		Scope(models.Visible).
		WhereEq("subject_type", models.SubjectPullRequest).
		Scope(models.HasSubjectURL).
		OrderByDesc("github_updated_at").
		Get(ctx)
	if err != nil {
		return err
	}

	finished, err := finishedPullRequests(ctx, gh, settings, pullRequests)
	if err != nil {
		return err
	}
	if err := sink.dismiss(ctx, finished); err != nil {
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
		return err
	}

	dismissed, err := actions.Dismiss(ctx, model.Query[models.Notification]().WhereIn("id", pending))
	if err != nil {
		return err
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

	return err
}
