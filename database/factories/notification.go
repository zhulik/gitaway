package factories

import (
	"time"

	"go.laravel.com/factory"

	"app/models"
)

// Notification builds a triaged inbox notification for tests and seeders.
var Notification = factory.New(func(fake *factory.Faker) models.Notification {
	updatedAt := fake.Past(7 * 24 * time.Hour)

	return models.Notification{
		ID:              fake.UUID(),
		Reason:          "mention",
		Unread:          true,
		SubjectTitle:    fake.Sentence(),
		SubjectType:     "Issue",
		HTMLURL:         "https://github.com/acme/app/issues/1",
		Repository:      "acme/app",
		RepositoryURL:   "https://github.com/acme/app",
		OwnerAvatarURL:  "https://avatars.githubusercontent.com/u/1",
		Private:         false,
		GitHubUpdatedAt: updatedAt,
		TriagedAt:       &updatedAt,
	}
})
