package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/queue"
)

func createJobsTable(ctx context.Context) error {
	err := queue.CreateTables(ctx)
	if err != nil {
		return fmt.Errorf("create jobs tables: %w", err)
	}

	return nil
}
