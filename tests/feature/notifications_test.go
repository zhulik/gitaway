package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/queuetest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestNotificationsIndexRendersFromDatabase(t *testing.T) {
	client := tests.New(t)

	older := client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "1"
		n.SubjectTitle = "Older issue"
		n.GitHubUpdatedAt = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	})
	newer := client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "2"
		n.SubjectTitle = "Newer PR"
		n.SubjectType = "PullRequest"
		n.GitHubUpdatedAt = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	})

	client.Get("/").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertPropCount("notifications", 2).
		AssertProp("notifications.0.id", newer.ID).
		AssertProp("notifications.1.id", older.ID)
}

func TestNotificationsIndexNeverStartsASync(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)

	client.Get("/").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertPropCount("notifications", 0)

	queued.AssertNothingPushed()
}

func TestNotificationsIndexHidesDismissedAndUntriagedRows(t *testing.T) {
	client := tests.New(t)
	visible := client.Create(factories.Notification)
	client.Create(factories.Notification, func(n *models.Notification) {
		now := client.Now()
		n.DismissedAt = &now
	})
	client.Create(factories.Notification, func(n *models.Notification) { n.TriagedAt = nil })

	client.Get("/").
		AssertPropCount("notifications", 1).
		AssertProp("notifications.0.id", visible.ID).
		AssertProp("pendingCount", 1)
}

func TestNotificationsRefreshSyncsFromGitHub(t *testing.T) {
	client := tests.New(t)
	base := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	gh := &fakeGitHub{threads: makeThreads(1, base)}
	useGitHub(t, client, gh)

	client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "stale"
		n.SubjectTitle = "Stale thread"
		n.GitHubUpdatedAt = base.Add(-time.Hour)
	})

	client.From("/").
		Post("/notifications/sync", nil).
		AssertRedirect("/")

	client.Get("/").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertPropCount("notifications", 1).
		AssertProp("notifications.0.id", "1")
}
