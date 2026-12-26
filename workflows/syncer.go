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

type cleanupSink struct {
	gh    *github.Client
	state *syncState
}

func (s *cleanupSink) Dismiss(ctx context.Context, ids []string) error {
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

	s.state.Dismissed = true
	s.state.Changed = true
	s.state.Details.Dismissed = append(s.state.Details.Dismissed, pending...)

	return nil
}

func (s *cleanupSink) MarkDone(ctx context.Context, ids []string) error {
	marked, err := jobs.MarkReadThreadsDone(ctx, s.gh, ids)

	s.state.Details.MarkedDone = append(s.state.Details.MarkedDone, marked...)

	if len(marked) > 0 {
		s.state.Changed = true
	}

	if err != nil {
		return fmt.Errorf("mark read threads done: %w", err)
	}

	return nil
}

func runCleanup(ctx context.Context, gh *github.Client, state *syncState) error {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}

	err = jobs.RunCleanup(ctx, gh, settings, &cleanupSink{gh: gh, state: state})
	if err != nil {
		return fmt.Errorf("run cleanup: %w", err)
	}

	return nil
}

func markDismissedDone(ctx context.Context, gh *github.Client, state *syncState) error {
	for _, id := range state.Details.Dismissed {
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

		err = jobs.MarkDismissedDone(ctx, gh, notification)
		if github.IsRateLimited(err) {
			slog.WarnContext(ctx, "GitHub rate limit reached, remaining dismissals wait for the flush", "error", err)

			return nil
		}

		if err != nil {
			slog.WarnContext(ctx, "Marking a notification done failed", "id", notification.ID, "error", err)

			continue
		}

		state.Details.MarkedDone = append(state.Details.MarkedDone, id)
		state.Changed = true
	}

	return nil
}

func persistProgress(ctx context.Context, record *models.NotificationSync, state syncState) error {
	if record == nil {
		return nil
	}

	record.Details = db.NewJSON(state.Details)
	record.Full = record.Full || state.Swept

	err := jobs.SaveSync(ctx, record)
	if err != nil {
		return fmt.Errorf("save sync progress: %w", err)
	}

	return nil
}

func announce(ctx context.Context, state syncState) error {
	if state.Dismissed {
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

	if state.Changed {
		err := event.Dispatch(ctx, events.NotificationsChanged{})
		if err != nil {
			return fmt.Errorf("announce notification changes: %w", err)
		}
	}

	return nil
}
