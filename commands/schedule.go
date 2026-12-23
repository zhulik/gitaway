package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/jobs"
)

// Schedule runs a notification sync and a GitHub write flush every minute, and
// prunes sync history every hour.
func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Job(jobs.SyncNotifications{}).Name("notifications-sync").EveryMinute()
	s.Job(jobs.FlushGitHubWrites{}).Name("github-writes-flush").EveryMinute()
	s.Call("notification-syncs-prune", jobs.PruneNotificationSyncs).Hourly()
}
