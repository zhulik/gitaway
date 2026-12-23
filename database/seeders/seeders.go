package seeders

import (
	"context"
	"fmt"

	laravel "go.laravel.com"

	"app/database/factories"
	"app/models"
)

// All lists the seeders that database:seed runs.
var All = []laravel.Seeder{
	{Name: "database", Run: database, WithoutEvents: true},
}

func database(ctx context.Context) error {
	// _, err := factories.User.CreateMany(ctx, 10)
	_, err := factories.User.Create(ctx, func(user *models.User) {
		user.Name = "Test User"
		user.Email = "test@example.com"
	})
	if err != nil {
		return fmt.Errorf("seed user: %w", err)
	}

	return nil
}
