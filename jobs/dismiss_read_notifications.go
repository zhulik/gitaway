package jobs

import (
	"context"
	"log/slog"
	"time"

	"go.laravel.com/queue"

	"app/github"
	"app/models"
	"app/services"
)

const readWritesPerRun = 100

// DismissReadNotifications marks read GitHub threads as done when that setting
// is on.
type DismissReadNotifications struct{}

// JobOptions times the job out at five minutes and treats overlapping runs as
// the same job for ten minutes.
func (DismissReadNotifications) JobOptions() queue.Options {
	return queue.Options{Timeout: 5 * time.Minute, UniqueFor: 10 * time.Minute}
}

// Handle marks every read thread that is still in GitHub's inbox as done, when
// the user turned that on.
func (DismissReadNotifications) Handle(ctx context.Context) error {
	settings, err := models.CurrentSettings(ctx)
	if err != nil || !settings.DismissReadNotifications {
		return err
	}

	gh := services.From(ctx).GitHub

	return cleanupReadNotifications(ctx, gh, jobCleanup{gh: gh})
}

func readThreads(ctx context.Context, gh *github.Client) ([]github.Notification, error) {
	var read []github.Notification
	for page := 1; ; page++ {
		items, hasNext, err := gh.InboxPage(ctx, page)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if !item.Unread {
				read = append(read, item)
			}
		}
		if !hasNext {
			return read, nil
		}
	}
}

// markReadThreadsDone writes to GitHub directly, because read threads have no
// row to dismiss. Whatever it doesn't get to is found again by the next run.
func markReadThreadsDone(ctx context.Context, gh *github.Client, ids []string) ([]string, error) {
	var marked []string
	for _, id := range ids[:min(len(ids), readWritesPerRun)] {
		err := markReadThreadDone(ctx, gh, id)
		if ctx.Err() != nil {
			return marked, ctx.Err()
		}
		if err != nil {
			slog.WarnContext(ctx, "Marking a read notification done failed", "id", id, "error", err)
		} else {
			marked = append(marked, id)
		}
		if github.IsRateLimited(err) {
			return marked, nil
		}
	}

	return marked, nil
}

func markReadThreadDone(ctx context.Context, gh *github.Client, id string) error {
	// New activity since the inbox was listed makes the thread unread again...
	unread, err := gh.ThreadUnread(ctx, id)
	if err != nil || unread {
		return err
	}

	return gh.MarkThreadDone(ctx, id)
}
