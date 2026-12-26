package jobs

import (
	"context"
	"fmt"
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
	// githubWritesLease is how long one flush holds the GitHub writes lock.
	githubWritesLease = 2 * time.Minute
	// flushTimeout is how long one GitHub writes flush may run.
	flushTimeout    = 110 * time.Second
	maxDoneAttempts = 5
)

// FlushGitHubWrites marks dismissed notifications done on GitHub.
type FlushGitHubWrites struct{}

// JobOptions times the flush out at 110 seconds.
func (FlushGitHubWrites) JobOptions() queue.Options {
	return queue.Options{Timeout: flushTimeout}
}

// Handle marks dismissed notifications done on GitHub, trying each at most once
// per run. It does nothing while another run is active.
func (FlushGitHubWrites) Handle(ctx context.Context) error {
	_, err := cache.Lock(githubWritesLock, githubWritesLease).Run(ctx, func(ctx context.Context) error {
		f := flusher{gh: services.From(ctx).GitHub}

		return f.run(ctx)
	})
	if err != nil {
		return fmt.Errorf("flush github writes: %w", err)
	}

	return nil
}

type flusher struct {
	gh    *github.Client
	tried []string
}

func (f *flusher) run(ctx context.Context) error {
	deadline := date.Now(ctx).Add(githubWritesBudget)

	for date.Now(ctx).Before(deadline) {
		err := ctx.Err()
		if err != nil {
			return fmt.Errorf("flush github writes: %w", err)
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

func (f *flusher) next(ctx context.Context) (bool, error) {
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
		return false, fmt.Errorf("load next dismissed notification: %w", err)
	}

	f.tried = append(f.tried, notification.ID)

	err = f.pushDone(ctx, notification)
	if err != nil {
		return true, err
	}

	return true, nil
}

// MarkDismissedDone marks a dismissed notification done on GitHub and deletes
// its local row only if github_updated_at still matches, so concurrent activity
// is never wiped out.
func MarkDismissedDone(ctx context.Context, gh *github.Client, notification models.Notification) error {
	err := gh.MarkThreadDone(ctx, notification.ID)
	if err != nil {
		return fmt.Errorf("mark thread %s done: %w", notification.ID, err)
	}

	_, err = model.Query[models.Notification]().
		Scope(models.Dismissed).
		WhereEq("id", notification.ID).
		WhereEq("github_updated_at", notification.GitHubUpdatedAt).
		Delete(ctx)
	if err != nil {
		return fmt.Errorf("delete dismissed notification %s: %w", notification.ID, err)
	}

	return nil
}

func (f *flusher) pushDone(ctx context.Context, notification models.Notification) error {
	// New activity un-dismisses the row while the request is in flight...
	pending := model.Query[models.Notification]().
		Scope(models.Dismissed).
		WhereEq("id", notification.ID).
		WhereEq("github_updated_at", notification.GitHubUpdatedAt)

	err := MarkDismissedDone(ctx, f.gh, notification)
	if err == nil {
		return nil
	}

	if github.IsRateLimited(err) || ctx.Err() != nil {
		return err
	}

	slog.WarnContext(
		ctx,
		"Marking a notification done failed",
		"id", notification.ID,
		"attempt", notification.DoneAttempts+1,
		"error", err,
	)

	if notification.DoneAttempts+1 < maxDoneAttempts {
		_, err = pending.Increment(ctx, "done_attempts", 1)
		if err != nil {
			return fmt.Errorf("increment done attempts for %s: %w", notification.ID, err)
		}

		return nil
	}

	_, err = pending.Update(ctx, db.Values{"dismissed_at": nil, "done_attempts": 0})
	if err != nil {
		return fmt.Errorf("restore notification %s: %w", notification.ID, err)
	}

	err = event.Dispatch(ctx, events.NotificationsChanged{})
	if err != nil {
		return fmt.Errorf("announce notification changes: %w", err)
	}

	return nil
}
