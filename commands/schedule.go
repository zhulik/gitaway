package commands

import (
	"context"
	"fmt"

	"go.laravel.com/schedule"
	"go.laravel.com/workflow"

	"app/jobs"
	"app/workflows"
)

// Schedule runs a notification sync and a GitHub write flush every minute, and
// prunes sync history every hour. Refactored as part of PLAN-0006.
func Schedule(_ context.Context, sched *schedule.Schedule) {
	sched.Call("notifications-sync", func(ctx context.Context) error {
		_, err := workflow.StartOnce(ctx, workflows.NotificationsSyncKey, workflows.SyncNotifications{})
		if err != nil {
			return fmt.Errorf("start notifications sync workflow: %w", err)
		}

		return nil
	}).EveryMinute()
	sched.Job(jobs.FlushGitHubWrites{}).Name("github-writes-flush").EveryMinute()
	sched.Command("workflow:recover").EveryFiveMinutes()
	sched.Command("workflow:prune").Daily()
	sched.Call("notification-syncs-prune", jobs.PruneNotificationSyncs).Hourly()
}
