package actions

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/events"
	"app/models"
)

// DismissNotifications marks the given notifications as done and announces the
// change when any row was hidden.
func DismissNotifications(ctx context.Context, ids []string) error {
	dismissed, err := Dismiss(ctx, model.Query[models.Notification]().WhereIn("id", ids))
	if err != nil {
		return fmt.Errorf("dismiss notifications: %w", err)
	}

	if dismissed == 0 {
		return nil
	}

	return announceDismissal(ctx)
}

// Dismiss hides the matching rows without announcing it. They stay in the table
// until GitHub confirms, so the sync keeps counting them and does not insert
// them again.
func Dismiss(ctx context.Context, query *model.Builder[models.Notification]) (int64, error) {
	dismissed, err := query.Scope(models.NotDismissed).Update(ctx, db.Values{
		"dismissed_at":  date.Now(ctx),
		"done_attempts": 0,
	})
	if err != nil {
		return 0, fmt.Errorf("dismiss notifications: %w", err)
	}

	return dismissed, nil
}

func announceDismissal(ctx context.Context) error {
	err := event.Dispatch(ctx, events.GitHubWritesPending{})
	if err != nil {
		return fmt.Errorf("announce pending github writes: %w", err)
	}

	err = event.Dispatch(ctx, events.NotificationsChanged{})
	if err != nil {
		return fmt.Errorf("announce notification changes: %w", err)
	}

	return nil
}
