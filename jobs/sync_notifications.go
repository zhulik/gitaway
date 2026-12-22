package jobs

import (
	"context"
	"time"

	"go.laravel.com/queue"

	"app/actions"
)

type SyncNotifications struct {
	Full bool
}

func (SyncNotifications) JobOptions() queue.Options {
	return queue.Options{
		Tries:   3,
		Backoff: []time.Duration{10 * time.Second, time.Minute},
		Timeout: 3 * time.Minute,
	}
}

func (j SyncNotifications) Handle(ctx context.Context) error {
	return actions.SyncNotifications(ctx, j.Full)
}
