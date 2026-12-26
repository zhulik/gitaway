package feature_test

import (
	"testing"

	"go.laravel.com/workflowtest"

	"app/tests"
	"app/workflows"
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

	workflowtest.Start(client, workflows.SyncNotifications{}).AssertFailed()

	client.From("/").Post("/notifications/sync", nil).AssertRedirect("/")
}
