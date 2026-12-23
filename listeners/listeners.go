package listeners

import (
	"context"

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

	return err
}
