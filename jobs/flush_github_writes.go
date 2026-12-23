package jobs

import (
	"context"
	"log/slog"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/events"
	"app/github"
	"app/models"
	"app/services"
)

const (
	githubWritesLock   = "github:writes"
	githubWritesBudget = 50 * time.Second
	maxDoneAttempts    = 5
)

// FlushGitHubWrites marks dismissed notifications done on GitHub.
type FlushGitHubWrites struct{}

// JobOptions times the flush out at 110 seconds.
func (FlushGitHubWrites) JobOptions() queue.Options {
	return queue.Options{Timeout: 110 * time.Second}
}

// Handle marks dismissed notifications done on GitHub, trying each at most once
// per run. It does nothing while another run is active.
func (FlushGitHubWrites) Handle(ctx context.Context) error {
	_, err := cache.Lock(githubWritesLock, 2*time.Minute).Run(ctx, func(ctx context.Context) error {
		f := flusher{gh: services.From(ctx).GitHub}

		return f.run(ctx)
	})

	return err
}

type flusher struct {
	gh    *github.Client
	tried []string
}

func (f *flusher) run(ctx context.Context) error {
	deadline := date.Now(ctx).Add(githubWritesBudget)

	for date.Now(ctx).Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}

		more, err := f.next(ctx)
		if github.IsRateLimited(err) {
			slog.WarnContext(ctx, "GitHub rate limit reached, writes continue in the next run", "error", err)
			return nil
		}
		if err != nil || !more {
			return err
		}
	}

	return nil
}

func (f *flusher) next(ctx context.Context) (more bool, err error) {
	notification, err := model.Query[models.Notification]().
		Scope(models.Dismissed).
		WhereNotIn("id", f.tried).
		OrderBy("dismissed_at").
		OrderBy("id").
		First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	f.tried = append(f.tried, notification.ID)

	return true, f.pushDone(ctx, notification)
}

func (f *flusher) pushDone(ctx context.Context, notification models.Notification) error {
	// New activity un-dismisses the row while the request is in flight...
	pending := model.Query[models.Notification]().
		Scope(models.Dismissed).
		WhereEq("id", notification.ID).
		WhereEq("github_updated_at", notification.GitHubUpdatedAt)

	err := f.gh.MarkThreadDone(ctx, notification.ID)
	if err == nil {
		_, err := pending.Delete(ctx)
		return err
	}
	if github.IsRateLimited(err) || ctx.Err() != nil {
		return err
	}

	slog.WarnContext(ctx, "Marking a notification done failed", "id", notification.ID, "attempt", notification.DoneAttempts+1, "error", err)

	if notification.DoneAttempts+1 < maxDoneAttempts {
		_, err := pending.Increment(ctx, "done_attempts", 1)
		return err
	}

	if _, err := pending.Update(ctx, db.Values{"dismissed_at": nil, "done_attempts": 0}); err != nil {
		return err
	}

	return event.Dispatch(ctx, events.NotificationsChanged{})
}
