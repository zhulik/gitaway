package migrations

import "go.laravel.com/db"

// All lists the migrations in the order they run.
var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_sessions_table", Run: createSessionsTable},
	{Name: "0001_01_01_000002_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000003_create_jobs_table", Run: createJobsTable},
	{Name: "0002_01_01_000000_create_notifications_table", Run: createNotificationsTable},
	{Name: "2026_12_22_123021_add_dismissal_to_notifications_table", Run: addDismissalToNotificationsTable},
	{Name: "2026_12_22_123025_add_triage_to_notifications_table", Run: addTriageToNotificationsTable},
	{Name: "2026_12_22_123027_create_ignored_authors_table", Run: createIgnoredAuthorsTable},
	{Name: "2026_12_22_123030_create_settings_table", Run: createSettingsTable},
	{
		Name: "2026_12_22_154000_add_dismiss_read_notifications_to_settings_table",
		Run:  addDismissReadNotificationsToSettingsTable,
	},
	{
		Name: "2026_12_22_154500_add_dismiss_closed_pull_requests_to_settings_table",
		Run:  addDismissClosedPullRequestsToSettingsTable,
	},
	{Name: "2026_12_22_200000_create_notification_syncs_table", Run: createNotificationSyncsTable},
	{Name: "2026_12_22_210000_add_draft_to_notifications_table", Run: addDraftToNotificationsTable},
	{Name: "2026_12_26_203500_create_workflow_tables", Run: createWorkflowTables}, // PLAN-0006
}
