package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/schema"
)

// addDraftToNotificationsTable stores whether a pull request is a draft, so
// Merge can hide drafts without calling GitHub on every page load. Was
// implemented as part of PLAN-0001.
func addDraftToNotificationsTable(ctx context.Context) error {
	err := schema.Alter(ctx, "notifications", func(table *schema.Blueprint) {
		table.Boolean("draft").Nullable()
	})
	if err != nil {
		return fmt.Errorf("add draft to notifications table: %w", err)
	}

	return nil
}
