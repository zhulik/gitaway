package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addDismissClosedPullRequestsToSettingsTable(ctx context.Context) error {
	return schema.Alter(ctx, "settings", func(table *schema.Blueprint) {
		table.Boolean("dismiss_closed_pull_requests").Default(false)
	})
}
