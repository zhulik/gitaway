package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/cache"
)

func createCacheTable(ctx context.Context) error {
	err := cache.CreateTables(ctx)
	if err != nil {
		return fmt.Errorf("create cache tables: %w", err)
	}

	return nil
}
