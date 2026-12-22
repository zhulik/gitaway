package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addDismissReadNotificationsToSettingsTable(ctx context.Context) error {
	return schema.Alter(ctx, "settings", func(table *schema.Blueprint) {
		table.Boolean("dismiss_read_notifications").Default(false)
	})
}
