package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/schema"
)

func addDismissClosedPullRequestsToSettingsTable(ctx context.Context) error {
	err := schema.Alter(ctx, "settings", func(table *schema.Blueprint) {
		table.Boolean("dismiss_closed_pull_requests").Default(false)
	})
	if err != nil {
		return fmt.Errorf("add dismiss closed pull requests to settings table: %w", err)
	}

	return nil
}
