package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSettingsTable(ctx context.Context) error {
	return schema.Create(ctx, "settings", func(table *schema.Blueprint) {
		table.ID()
		table.Boolean("dismiss_merged_pull_requests").Default(false)
		table.Timestamps()
	})
}
