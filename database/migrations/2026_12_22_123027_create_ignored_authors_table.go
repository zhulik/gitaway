package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createIgnoredAuthorsTable(ctx context.Context) error {
	return schema.Create(ctx, "ignored_authors", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("github_id").Unique()
		table.String("login")
		table.Text("avatar_url").Nullable()
		table.Timestamps()
	})
}
