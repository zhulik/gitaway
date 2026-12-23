package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/session"
)

func createSessionsTable(ctx context.Context) error {
	err := session.CreateTable(ctx)
	if err != nil {
		return fmt.Errorf("create sessions table: %w", err)
	}

	return nil
}
