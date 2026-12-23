package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/schema"
)

func addDismissalToNotificationsTable(ctx context.Context) error {
	err := schema.Alter(ctx, "notifications", func(table *schema.Blueprint) {
		table.Timestamp("dismissed_at").Nullable().Index()
		table.SmallInteger("done_attempts").Default(0)

		table.Index("repository")
	})
	if err != nil {
		return fmt.Errorf("add dismissal to notifications table: %w", err)
	}

	return nil
}
