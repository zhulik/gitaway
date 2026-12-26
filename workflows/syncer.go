package workflows

import (
	"context"
	"fmt"
	"log/slog"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/actions"
	"app/events"
	"app/github"
	"app/jobs"
	"app/models"
)

type workflowSyncer struct {
	gh        *github.Client
	record    *models.NotificationSync
	details   models.NotificationSyncDetails
	changed   bool
	dismissed bool
	triaged   bool
	swept     bool
}

func newWorkflowSyncer(
	gh *github.Client,
	record *models.NotificationSync,
	details models.NotificationSyncDetails,
) *workflowSyncer {
	return &workflowSyncer{
		gh:      gh,
		record:  record,
		details: details,
	}
}

func (s *workflowSyncer) Dismiss(ctx context.Context, ids []string) error {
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

func (s *workflowSyncer) MarkDone(ctx context.Context, ids []string) error {
	marked, err := jobs.MarkReadThreadsDone(ctx, s.gh, ids)

	s.details.MarkedDone = append(s.details.MarkedDone, marked...)

	if len(marked) > 0 {
		s.changed = true
	}

	if err != nil {
		return fmt.Errorf("mark read threads done: %w", err)
	}

	return nil
}

func (s *workflowSyncer) cleanup(ctx context.Context) error {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}

	err = jobs.RunCleanup(ctx, s.gh, settings, s)
	if err != nil {
		return fmt.Errorf("run cleanup: %w", err)
	}

	return nil
}

func (s *workflowSyncer) markDismissedDone(ctx context.Context) error {
	for _, id := range s.details.Dismissed {
		err := ctx.Err()
		if err != nil {
			return fmt.Errorf("mark dismissed notifications done: %w", err)
		}

		notification, err := model.Query[models.Notification]().
			Scope(models.Dismissed).
			WhereEq("id", id).
			First(ctx)
		if db.IsNotFound(err) {
			continue
		}

		if err != nil {
			return fmt.Errorf("load dismissed notification %s: %w", id, err)
		}

		err = s.gh.MarkThreadDone(ctx, notification.ID)
		if github.IsRateLimited(err) {
			slog.WarnContext(ctx, "GitHub rate limit reached, remaining dismissals wait for the flush", "error", err)

			return nil
		}

		if err != nil {
			slog.WarnContext(ctx, "Marking a notification done failed", "id", notification.ID, "error", err)

			continue
		}

		pending := model.Query[models.Notification]().
			Scope(models.Dismissed).
			WhereEq("id", notification.ID).
			WhereEq("github_updated_at", notification.GitHubUpdatedAt)

		_, err = pending.Delete(ctx)
		if err != nil {
			return fmt.Errorf("delete dismissed notification %s: %w", notification.ID, err)
		}

		s.details.MarkedDone = append(s.details.MarkedDone, id)
		s.changed = true
	}

	return nil
}

func (s *workflowSyncer) persistProgress(ctx context.Context) error {
	if s.record == nil {
		return nil
	}

	s.record.Details = db.NewJSON(s.details)
	s.record.Full = s.record.Full || s.swept

	err := jobs.SaveSync(ctx, s.record)
	if err != nil {
		return fmt.Errorf("save sync progress: %w", err)
	}

	return nil
}

func (s *workflowSyncer) announce(ctx context.Context) error {
	if s.dismissed {
		pending, err := model.Query[models.Notification]().Scope(models.Dismissed).Exists(ctx)
		if err != nil {
			return fmt.Errorf("check pending dismissals: %w", err)
		}

		if pending {
			err := event.Dispatch(ctx, events.GitHubWritesPending{})
			if err != nil {
				return fmt.Errorf("announce pending github writes: %w", err)
			}
		}
	}

	if s.changed {
		err := event.Dispatch(ctx, events.NotificationsChanged{})
		if err != nil {
			return fmt.Errorf("announce notification changes: %w", err)
		}
	}

	return nil
}
