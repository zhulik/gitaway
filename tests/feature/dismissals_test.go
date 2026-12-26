package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/broadcasttest"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/database/factories"
	"app/events"
	"app/jobs"
	"app/models"
	"app/tests"
	"app/workflows"

	"go.laravel.com/workflowtest"
)

var base = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

func syncNow(t *testing.T, client *laraveltest.Client, full bool) {
	t.Helper()

	client.Travel(11 * time.Second)
	workflowtest.Start(client, workflows.SyncNotifications{Refresh: full}).AssertCompleted()
}

func assertVisible(t *testing.T, client *laraveltest.Client, want ...string) {
	t.Helper()

	got, err := model.Query[models.Notification]().
		Scope(models.Visible).
		OrderBy("id").
		Pluck[string](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != len(want) {
		t.Fatalf("visible notifications are %v, want %v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("visible notifications are %v, want %v", got, want)
		}
	}
}

func dismissBody(ids ...string) map[string]any {
	return map[string]any{"ids": ids}
}

func TestDismissingNotificationsMarksThemDoneOnGitHub(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(3, base)}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	client.DeleteJSON("/notifications", dismissBody("1", "3", "unknown")).AssertRedirect("/")

	assertVisible(t, client, "2")
	client.AssertDatabaseCount("notifications", 1)

	if gh.called("DELETE /notifications/threads/1") != 1 || gh.called("DELETE /notifications/threads/3") != 1 {
		t.Errorf("GitHub was called with %v", gh.calls)
	}
}

func TestDismissingNeedsIDs(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.DeleteJSON("/notifications", dismissBody()).AssertInvalid("ids")
}

func TestFlushDoesNothingWhileAnotherFlushHoldsTheLock(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{}
	useGitHub(t, client, gh)
	now := client.Now()
	notification := client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "1"
		n.DismissedAt = &now
	})

	lock := cache.Lock("github:writes", time.Minute)

	acquired, err := lock.Acquire(client.Context())
	if err != nil || !acquired {
		t.Fatalf("could not hold the writes lock: acquired=%v err=%v", acquired, err)
	}

	t.Cleanup(func() { _, _ = lock.Release(client.Context()) })

	client.Attempt(jobs.FlushGitHubWrites{}).AssertSucceeded()

	if gh.called("DELETE") != 0 {
		t.Errorf("flush wrote to GitHub while the lock was held: %v", gh.calls)
	}

	client.AssertModelExists(&notification)
}

func TestARateLimitDuringSyncLeavesDismissalsForTheFlush(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: mergedThreads(), rateLimitDone: true}
	useGitHub(t, client, gh)
	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true})

	syncNow(t, client, false)

	assertVisible(t, client, "2", "3", "4")
	client.AssertDatabaseHas("notifications", db.Values{"id": "1"})

	if gh.called("DELETE /notifications/threads/1") == 0 {
		t.Errorf("the dismissed thread was not written to GitHub: %v", gh.calls)
	}
}

func TestSyncKeepsAPendingDismissalHidden(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(3, base)}
	useGitHub(t, client, gh)
	syncNow(t, client, false)
	queued := queuetest.New(client)

	client.DeleteJSON("/notifications", dismissBody("1")).AssertRedirect("/")
	queued.AssertPushed[jobs.FlushGitHubWrites]()
	assertVisible(t, client, "2", "3")

	gh.requests.Store(0)
	syncNow(t, client, false)

	if got := gh.requests.Load(); got != 1 {
		t.Errorf("the sync cost %d requests, want 1", got)
	}

	syncNow(t, client, true)
	assertVisible(t, client, "2", "3")
	client.AssertDatabaseCount("notifications", 3)
}

func TestNewActivityUndoesAPendingDismissal(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(2, base)}
	useGitHub(t, client, gh)
	syncNow(t, client, false)
	queuetest.New(client)
	client.DeleteJSON("/notifications", dismissBody("2")).AssertRedirect("/")

	gh.threads[1].UpdatedAt = base.Add(time.Minute)

	syncNow(t, client, false)

	assertVisible(t, client, "1", "2")
}

func TestANotificationReappearsAfterFiveFailedAttempts(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{failDone: true}
	useGitHub(t, client, gh)
	now := client.Now()
	notification := client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "1"
		n.DismissedAt = &now
	})

	for range 4 {
		client.Attempt(jobs.FlushGitHubWrites{}).AssertSucceeded()
	}

	assertVisible(t, client)

	client.Attempt(jobs.FlushGitHubWrites{}).AssertSucceeded()
	assertVisible(t, client, notification.ID)

	if got := gh.called("DELETE"); got != 5 {
		t.Errorf("GitHub was called %d times, want 5", got)
	}
}

func TestAThreadAlreadyGoneCountsAsDone(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{})
	now := client.Now()
	notification := client.Create(factories.Notification, func(n *models.Notification) { n.DismissedAt = &now })

	client.Attempt(jobs.FlushGitHubWrites{}).AssertSucceeded()

	client.AssertModelMissing(&notification)
}

func TestARateLimitStopsTheFlushWithoutUsingAttempts(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{rateLimitDone: true}
	useGitHub(t, client, gh)
	now := client.Now()
	client.CreateMany(2, factories.Notification, func(n *models.Notification) { n.DismissedAt = &now })

	client.Attempt(jobs.FlushGitHubWrites{}).AssertSucceeded()

	if got := gh.called("DELETE"); got != 1 {
		t.Errorf("GitHub was called %d times, want 1", got)
	}

	attempts, err := model.Query[models.Notification]().Sum[int64](client.Context(), "done_attempts")
	if err != nil || attempts != 0 {
		t.Errorf("%d attempts were recorded, want 0 (err=%v)", attempts, err)
	}
}

func TestBroadcastsFollowChangesToTheList(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(3, base)}
	useGitHub(t, client, gh)
	broadcasts := broadcasttest.New(client)

	syncNow(t, client, false)
	broadcasts.AssertBroadcastedTimes[events.NotificationsChanged](1)

	syncNow(t, client, false)
	broadcasts.AssertBroadcastedTimes[events.NotificationsChanged](1)

	client.DeleteJSON("/notifications", dismissBody("1")).AssertRedirect("/")
	broadcasts.AssertBroadcastedTimes[events.NotificationsChanged](2)

	client.PostJSON("/ignored-authors", map[string]any{"notificationId": "2"}).AssertRedirect("/")
	broadcasts.AssertBroadcastedTimes[events.NotificationsChanged](3)
}

func TestIgnoringARepositoryBroadcasts(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{})
	broadcasts := broadcasttest.New(client)
	notification := client.Create(factories.Notification)

	client.PostJSON("/ignored-repositories", map[string]any{
		"notificationIds": []string{notification.ID},
	}).AssertRedirect("/")

	broadcasts.AssertBroadcastedTimes[events.NotificationsChanged](1)
}
