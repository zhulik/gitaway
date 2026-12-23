package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/schema"
)

func createIgnoredAuthorsTable(ctx context.Context) error {
	err := schema.Create(ctx, "ignored_authors", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("github_id").Unique()
		table.String("login")
		table.Text("avatar_url").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return fmt.Errorf("create ignored authors table: %w", err)
	}

	return nil
}
