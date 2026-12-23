package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/schema"
)

func createNotificationsTable(ctx context.Context) error {
	err := schema.Create(ctx, "notifications", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.String("reason")
		table.Boolean("unread")
		table.Text("subject_title")
		table.String("subject_type")
		table.Text("html_url")
		table.String("repository")
		table.Text("repository_url")
		table.Text("owner_avatar_url")
		table.Boolean("private")
		table.Timestamp("github_updated_at").Index()
		table.Timestamps()
	})
	if err != nil {
		return fmt.Errorf("create notifications table: %w", err)
	}

	return nil
}
