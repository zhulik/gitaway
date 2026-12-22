package jobs

import (
	"context"

	"go.laravel.com/queue"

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
