package listeners

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/queue"

	"app/events"
	"app/jobs"
)

var All = []laravel.Listener{
	laravel.Listen(FlushGitHubWrites),
}

func FlushGitHubWrites(ctx context.Context, _ events.GitHubWritesPending) error {
	_, err := queue.Dispatch(ctx, jobs.FlushGitHubWrites{})

	return err
}
