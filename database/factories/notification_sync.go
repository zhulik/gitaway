package factories

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
)

// NotificationSync builds a succeeded incremental sync for tests and seeders.
var NotificationSync = factory.New(func(fake *factory.Faker) models.NotificationSync {
	started := fake.Past(24 * time.Hour)
	finished := started.Add(2 * time.Second)

	return models.NotificationSync{
		Full:       false,
		Status:     models.SyncSucceeded,
		StartedAt:  started,
		FinishedAt: &finished,
		Details:    db.NewJSON(models.EmptySyncDetails()),
	}
})
