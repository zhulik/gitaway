package listeners

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/queue"

	"app/events"
	"app/jobs"
)

// All lists the application's event listeners.
var All = []laravel.Listener{
	laravel.Listen(FlushGitHubWrites),
}

// FlushGitHubWrites queues a job that marks dismissed notifications done on
// GitHub.
func FlushGitHubWrites(ctx context.Context, _ events.GitHubWritesPending) error {
	_, err := queue.Dispatch(ctx, jobs.FlushGitHubWrites{})
	if err != nil {
		return fmt.Errorf("dispatch github writes flush: %w", err)
	}

	return nil
}
