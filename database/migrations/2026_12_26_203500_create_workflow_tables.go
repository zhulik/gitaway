package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/workflow"
)

// createWorkflowTables creates Laravel's durable workflow tables.
// Added as part of PLAN-0006.
func createWorkflowTables(ctx context.Context) error {
	err := workflow.CreateTables(ctx)
	if err != nil {
		return fmt.Errorf("create workflow tables: %w", err)
	}

	return nil
}
