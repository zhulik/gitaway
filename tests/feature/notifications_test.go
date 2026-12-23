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
	t.Parallel()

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
	t.Parallel()

	client := tests.New(t)
	queued := queuetest.New(client)

	client.Get("/").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertPropCount("notifications", 0)

	queued.AssertNothingPushed()
}

func TestNotificationsIndexHidesDismissedAndUntriagedRows(t *testing.T) {
	t.Parallel()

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
	t.Parallel()

	client := tests.New(t)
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

func TestNotificationsIndexListsSidebarRepositoriesByCount(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Create(factories.Notification, inboxNotification("1", "zeta/tools", "Zeta one", base))
	client.Create(factories.Notification, inboxNotification("2", "acme/api", "API one", base.Add(time.Minute)))
	client.Create(factories.Notification, inboxNotification("3", "acme/api", "API two", base.Add(2*time.Minute)))
	client.Create(factories.Notification, inboxNotification("4", "acme/app", "App one", base.Add(3*time.Minute)))
	client.Create(factories.Notification, inboxNotification("5", "acme/api", "API three", base.Add(4*time.Minute)))

	client.Get("/").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertPropCount("notifications", 5).
		AssertProp("notifications.0.id", "5").
		AssertProp("repository", nil).
		AssertProp("sort", "count").
		AssertProp("dir", "desc").
		AssertPropCount("repositories", 3).
		AssertProp("repositories.0.repository", "acme/api").
		AssertProp("repositories.0.count", 3).
		AssertProp("repositories.1.repository", "acme/app").
		AssertProp("repositories.1.count", 1).
		AssertProp("repositories.2.repository", "zeta/tools").
		AssertProp("repositories.2.count", 1)
}

func TestNotificationsRepositoryPathFiltersTheList(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Create(factories.Notification, inboxNotification("1", "acme/app", "App issue", base))
	api := client.Create(factories.Notification, inboxNotification("2", "acme/api", "API issue", base.Add(time.Minute)))

	client.Get("/repositories/acme/api").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertPropCount("notifications", 1).
		AssertProp("notifications.0.id", api.ID).
		AssertProp("repository", "acme/api").
		AssertPropCount("repositories", 2)
}

func TestNotificationsMissingRepositoryStillRenders(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	client.Create(factories.Notification, inboxNotification(
		"1",
		"acme/app",
		"App issue",
		time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC),
	))

	client.Get("/repositories/acme/api").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertPropCount("notifications", 0).
		AssertProp("repository", "acme/api").
		AssertPropCount("repositories", 1).
		AssertProp("repositories.0.repository", "acme/app")
}

func TestNotificationsRepositoriesIndexIsMissing(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Get("/repositories").AssertNotFound()
}

func TestNotificationsSortReordersTheSidebar(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	older := client.Create(factories.Notification, inboxNotification("1", "zeta/tools", "Older zeta", base))
	newer := client.Create(factories.Notification, inboxNotification("2", "acme/api", "Newer api", base.Add(time.Hour)))
	client.Create(factories.Notification, inboxNotification("3", "acme/api", "Newest api", base.Add(2*time.Hour)))

	client.Get("/?sort=name&dir=asc").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertProp("sort", "name").
		AssertProp("dir", "asc").
		AssertProp("repositories.0.repository", "acme/api").
		AssertProp("repositories.1.repository", "zeta/tools").
		AssertProp("notifications.0.id", "3").
		AssertProp("notifications.1.id", newer.ID).
		AssertProp("notifications.2.id", older.ID)

	client.Get("/?sort=updated&dir=asc").
		AssertProp("repositories.0.repository", "zeta/tools").
		AssertProp("repositories.1.repository", "acme/api").
		AssertProp("notifications.0.id", "3")
}

func TestNotificationsInvalidSortFallsBackToTheDefault(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Get("/?sort=nope&dir=sideways").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertProp("sort", "count").
		AssertProp("dir", "desc")
}

func TestNotificationsSidebarIgnoresDismissedAndUntriagedRows(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	visible := client.Create(factories.Notification, inboxNotification(
		"1",
		"acme/api",
		"Visible",
		time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC),
	))

	client.Create(factories.Notification, func(n *models.Notification) {
		now := client.Now()
		n.Repository = "acme/api"
		n.DismissedAt = &now
	})
	client.Create(factories.Notification, func(n *models.Notification) {
		n.Repository = "hidden/repo"
		n.TriagedAt = nil
	})

	client.Get("/").
		AssertPropCount("notifications", 1).
		AssertProp("notifications.0.id", visible.ID).
		AssertPropCount("repositories", 1).
		AssertProp("repositories.0.repository", "acme/api").
		AssertProp("repositories.0.count", 1)
}

func TestNotificationsRefreshKeepsTheFilteredURL(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(1, base)}
	useGitHub(t, client, gh)

	client.From("/repositories/acme/api?sort=name&dir=asc").
		Post("/notifications/sync", nil).
		AssertRedirect("/repositories/acme/api?sort=name&dir=asc")
}

func TestNotificationsIndexLeavesViewerUnknownUntilASync(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Get("/").AssertProp("viewerId", nil)
}

func TestNotificationsIndexShowsGitHubHTMLURLsAfterASync(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: []fakeThread{
		{ID: "1", Title: "Issue", UpdatedAt: base, Type: "Issue"},
		{ID: "2", Title: "CI", UpdatedAt: base.Add(-time.Minute), Type: "CheckSuite"},
	}})
	syncNow(t, client, false)

	client.Get("/").
		AssertProp("notifications.0.htmlUrl", "https://github.com/acme/app/issues/1").
		AssertProp("notifications.1.htmlUrl", "https://github.com/acme/app/actions")
}

func TestNotificationsSortCountAscending(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	client.Create(factories.Notification, inboxNotification("1", "zeta/tools", "Zeta", base))
	client.Create(factories.Notification, inboxNotification("2", "acme/api", "API one", base.Add(time.Minute)))
	client.Create(factories.Notification, inboxNotification("3", "acme/api", "API two", base.Add(2*time.Minute)))

	client.Get("/repositories/acme/api?sort=count&dir=asc").
		AssertOK().
		AssertInertia("Notifications/Index").
		AssertProp("sort", "count").
		AssertProp("dir", "asc").
		AssertProp("repository", "acme/api").
		AssertProp("repositories.0.repository", "zeta/tools").
		AssertProp("repositories.1.repository", "acme/api").
		AssertPropCount("notifications", 2)
}

func TestDismissingRejectsAnEmptyID(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.DeleteJSON("/notifications", dismissBody("")).AssertInvalid("ids.0")
}

func inboxNotification(id, repository, title string, updatedAt time.Time) func(*models.Notification) {
	return func(notification *models.Notification) {
		notification.ID = id
		notification.Repository = repository
		notification.RepositoryURL = "https://github.com/" + repository
		notification.SubjectTitle = title
		notification.GitHubUpdatedAt = updatedAt
		notification.TriagedAt = &updatedAt
	}
}
