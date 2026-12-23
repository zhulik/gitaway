package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/schema"
)

func createSettingsTable(ctx context.Context) error {
	err := schema.Create(ctx, "settings", func(table *schema.Blueprint) {
		table.ID()
		table.Boolean("dismiss_merged_pull_requests").Default(false)
		table.Timestamps()
	})
	if err != nil {
		return fmt.Errorf("create settings table: %w", err)
	}

	return nil
}
