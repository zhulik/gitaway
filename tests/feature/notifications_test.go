package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/github"
	"app/models"
	"app/services"
	"app/tests"
)

func TestNotificationsIndexRendersFromDatabase(t *testing.T) {
	client := tests.New(t)
	markNotificationsSynced(t, client)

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

func TestNotificationsIndexSyncsOnFirstVisit(t *testing.T) {
	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(2, time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC))}
	srv := gh.server(t)
	services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL))

	client.Get("/").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertPropCount("notifications", 2).
		AssertProp("notifications.0.id", "1").
		AssertProp("notifications.1.id", "2")
}

func TestNotificationsRefreshSyncsFromGitHub(t *testing.T) {
	client := tests.New(t)
	base := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	gh := &fakeGitHub{threads: makeThreads(1, base)}
	srv := gh.server(t)
	services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL))

	client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "stale"
		n.SubjectTitle = "Stale thread"
		n.GitHubUpdatedAt = base.Add(-time.Hour)
	})
	markNotificationsSynced(t, client)

	client.From("/").
		Post("/notifications/sync", nil).
		AssertRedirect("/")

	client.Get("/").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertPropCount("notifications", 1).
		AssertProp("notifications.0.id", "1")
}

func markNotificationsSynced(t *testing.T, client *laraveltest.Client) {
	t.Helper()

	if err := cache.Put(client.Context(), "notifications:synced_at", time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC), time.Hour); err != nil {
		t.Fatal(err)
	}
}
