package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addDraftToNotificationsTable(ctx context.Context) error {
	return schema.Alter(ctx, "notifications", func(table *schema.Blueprint) {
		table.Boolean("draft").Nullable()
	})
}
