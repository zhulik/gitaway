package factories

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
)

const (
	// syncStartedWithin is how far back a factory sync may have started.
	syncStartedWithin = 24 * time.Hour
	// syncDuration is the factory sync's finished-minus-started gap.
	syncDuration = 2 * time.Second
)

// NotificationSync builds a succeeded incremental sync for tests and seeders.
var NotificationSync = factory.New(func(fake *factory.Faker) models.NotificationSync {
	started := fake.Past(syncStartedWithin)
	finished := started.Add(syncDuration)

	return models.NotificationSync{
		Full:       false,
		Status:     models.SyncSucceeded,
		StartedAt:  started,
		FinishedAt: &finished,
		Details:    db.NewJSON(models.EmptySyncDetails()),
	}
})
