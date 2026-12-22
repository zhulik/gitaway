package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/jobs"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Job(jobs.SyncNotifications{}).Name("notifications-sync").EveryMinute()
	s.Job(jobs.SyncNotifications{Full: true}).Name("notifications-full-sync").HourlyAt(30)
	s.Job(jobs.FlushGitHubWrites{}).Name("github-writes-flush").EveryMinute()
}
