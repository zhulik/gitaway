package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addTriageToNotificationsTable(ctx context.Context) error {
	return schema.Alter(ctx, "notifications", func(table *schema.Blueprint) {
		table.Text("subject_url").Nullable()
		table.BigInteger("author_id").Nullable().Index()
		table.String("author_login").Nullable()
		table.Text("author_avatar_url").Nullable()
		table.String("subject_state").Nullable()
		table.Timestamp("triaged_at").Nullable()
	})
}
