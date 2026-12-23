package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/schema"
)

func createUsersTable(ctx context.Context) error {
	err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.Timestamp("email_verified_at").Nullable()
		table.String("password")
		table.RememberToken()
		table.Timestamps()
	})
	if err != nil {
		return fmt.Errorf("create users table: %w", err)
	}

	return nil
}
