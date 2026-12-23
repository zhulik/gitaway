package feature_test

import (
	"testing"

	"app/jobs"
	"app/tests"
)

func TestInboxStillRendersWhenGitHubTokenIsMissing(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Get("/").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertProp("viewerId", nil)
}

func TestSyncFailsWhenGitHubTokenIsMissing(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Attempt(jobs.SyncNotifications{}).AssertFailed()

	client.From("/").Post("/notifications/sync", nil).AssertServerError()
}
