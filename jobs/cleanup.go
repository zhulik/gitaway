package jobs

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
)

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

	if settings.DismissMergedPullRequests || settings.DismissClosedPullRequests {
		if err := s.dismissFinishedPullRequests(ctx, settings); err != nil {
			return err
		}
	}
	if settings.DismissReadNotifications {
		if err := s.dismissReadNotifications(ctx); err != nil {
			return err
		}
	}

	return s.persistProgress(ctx)
}

func (s *syncer) dismissFinishedPullRequests(ctx context.Context, settings models.Settings) error {
	pullRequests, err := model.Query[models.Notification]().
		Scope(models.Visible).
		WhereEq("subject_type", models.SubjectPullRequest).
		WhereNotNull("subject_url").
		OrderByDesc("github_updated_at").
		Get(ctx)
	if err != nil {
		return err
	}

	finished, err := finishedPullRequests(ctx, s.gh, settings, pullRequests)
	if err != nil {
		return err
	}
	if err := s.dismissIDs(ctx, finished); err != nil {
		return err
	}
	if settings.DismissReadNotifications {
		return nil
	}

	threads, err := readThreads(ctx, s.gh)
	if err != nil {
		return err
	}
	finished, err = finishedPullRequests(ctx, s.gh, settings, toNotificationModels(threads))
	if err != nil {
		return err
	}

	return s.markReadDone(ctx, finished)
}

func (s *syncer) dismissReadNotifications(ctx context.Context) error {
	threads, err := readThreads(ctx, s.gh)
	if err != nil {
		return err
	}

	ids := make([]string, len(threads))
	for i, thread := range threads {
		ids[i] = thread.ID
	}

	return s.markReadDone(ctx, ids)
}

func (s *syncer) dismissIDs(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	pending, err := model.Query[models.Notification]().
		WhereIn("id", ids).
		WhereNull("dismissed_at").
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

func (s *syncer) markReadDone(ctx context.Context, ids []string) error {
	marked, err := markReadThreadsDone(ctx, s.gh, ids)
	s.details.MarkedDone = append(s.details.MarkedDone, marked...)
	if len(marked) > 0 {
		s.changed = true
	}

	return err
}
