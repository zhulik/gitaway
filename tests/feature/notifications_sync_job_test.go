package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/model"

	"app/models"
	"app/tests"
	"app/workflows"
	"go.laravel.com/workflowtest"
)

func TestSyncNotificationsJobStoresUnreadThreads(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(2, time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC))}
	useGitHub(t, client, gh)

	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	client.AssertDatabaseCount("notification_syncs", 1)

	n, err := model.Query[models.Notification]().Count(client.Context())
	if err != nil || n != 2 {
		t.Fatalf("expected 2 rows, got %d (err=%v)", n, err)
	}
}
