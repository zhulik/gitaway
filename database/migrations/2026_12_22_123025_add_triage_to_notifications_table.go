package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/schema"
)

func addTriageToNotificationsTable(ctx context.Context) error {
	err := schema.Alter(ctx, "notifications", func(table *schema.Blueprint) {
		table.Text("subject_url").Nullable()
		table.BigInteger("author_id").Nullable().Index()
		table.String("author_login").Nullable()
		table.Text("author_avatar_url").Nullable()
		table.String("subject_state").Nullable()
		table.Timestamp("triaged_at").Nullable()
	})
	if err != nil {
		return fmt.Errorf("add triage to notifications table: %w", err)
	}

	return nil
}
