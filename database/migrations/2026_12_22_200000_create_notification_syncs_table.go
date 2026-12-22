package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createNotificationSyncsTable(ctx context.Context) error {
	return schema.Create(ctx, "notification_syncs", func(table *schema.Blueprint) {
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
}
