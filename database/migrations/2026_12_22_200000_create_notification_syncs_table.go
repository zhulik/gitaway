package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/schema"
)

func createNotificationSyncsTable(ctx context.Context) error {
	err := schema.Create(ctx, "notification_syncs", func(table *schema.Blueprint) {
		table.ID()
		table.Boolean("full").Default(false)
		table.String("status")
		table.Timestamp("started_at")
		table.Timestamp("finished_at").Nullable()
		table.Text("error").Nullable()
		table.JSONB("details")
		table.Timestamps()

		table.Index("started_at")
		table.Index("full", "finished_at")
	})
	if err != nil {
		return fmt.Errorf("create notification syncs table: %w", err)
	}

	return nil
}
