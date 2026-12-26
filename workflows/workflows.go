package workflows

// All lists the durable workflows registered with the application.
// Added as part of PLAN-0006.
var All = []any{
	SyncNotifications{},
}

// NotificationsSyncKey deduplicates concurrent notification sync runs via
// workflow.StartOnce. Added as part of PLAN-0006.
const NotificationsSyncKey = "notifications.sync"
