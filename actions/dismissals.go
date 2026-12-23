package actions

import (
	"context"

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
	if err != nil || dismissed == 0 {
		return err
	}

	return announceDismissal(ctx)
}

// Dismiss hides the matching rows without announcing it. They stay in the table
// until GitHub confirms, so the sync keeps counting them and does not insert
// them again.
func Dismiss(ctx context.Context, query *model.Builder[models.Notification]) (int64, error) {
	return query.Scope(models.NotDismissed).Update(ctx, db.Values{
		"dismissed_at":  date.Now(ctx),
		"done_attempts": 0,
	})
}

func announceDismissal(ctx context.Context) error {
	if err := event.Dispatch(ctx, events.GitHubWritesPending{}); err != nil {
		return err
	}

	return event.Dispatch(ctx, events.NotificationsChanged{})
}
