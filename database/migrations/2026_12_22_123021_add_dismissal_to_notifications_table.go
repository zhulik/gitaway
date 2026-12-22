package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addDismissalToNotificationsTable(ctx context.Context) error {
	return schema.Alter(ctx, "notifications", func(table *schema.Blueprint) {
		table.Timestamp("dismissed_at").Nullable().Index()
		table.SmallInteger("done_attempts").Default(0)

		table.Index("repository")
	})
}
