package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/schema"
)

func addDismissReadNotificationsToSettingsTable(ctx context.Context) error {
	err := schema.Alter(ctx, "settings", func(table *schema.Blueprint) {
		table.Boolean("dismiss_read_notifications").Default(false)
	})
	if err != nil {
		return fmt.Errorf("add dismiss read notifications to settings table: %w", err)
	}

	return nil
}
