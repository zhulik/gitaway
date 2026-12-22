package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/model"

	"app/jobs"
	"app/models"
	"app/tests"
)

func TestSyncNotifications(t *testing.T) {
	base := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

	t.Run("first sync stores all pages and second sync costs 1 request", func(t *testing.T) {
		client := tests.New(t)
		gh := &fakeGitHub{threads: makeThreads(120, base)}
		useGitHub(t, client, gh)

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}

		n, err := model.Query[models.Notification]().Count(client.Context())
		if err != nil || n != 120 {
			t.Fatalf("expected 120 rows, got %d (err=%v)", n, err)
		}
		if got := gh.requests.Load(); got != 4 {
			t.Fatalf("expected 4 requests (1 probe + 3 pages), got %d", got)
		}

		gh.requests.Store(0)
		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}
		if got := gh.requests.Load(); got != 1 {
			t.Fatalf("expected 1 request on steady state, got %d", got)
		}
	})

	t.Run("new thread on top costs 2 requests and existing thread activity updates without duplicate", func(t *testing.T) {
		client := tests.New(t)
		gh := &fakeGitHub{threads: makeThreads(60, base)}
		useGitHub(t, client, gh)

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}

		gh.requests.Store(0)
		gh.threads = append([]fakeThread{{ID: "999", Title: "New", UpdatedAt: base.Add(time.Minute)}}, gh.threads...)
		// Also bump thread 55 to the top
		for i := range gh.threads {
			if gh.threads[i].ID == "55" {
				gh.threads[i].UpdatedAt = base.Add(2 * time.Minute)
			}
		}

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}
		if got := gh.requests.Load(); got != 2 {
			t.Fatalf("expected 2 requests (probe + page 1), got %d", got)
		}
		n, err := model.Query[models.Notification]().Count(client.Context())
		if err != nil || n != 61 {
			t.Fatalf("expected 61 rows, got %d (err=%v)", n, err)
		}
	})

	t.Run("deletion in fetched window does not trigger full sweep", func(t *testing.T) {
		client := tests.New(t)
		gh := &fakeGitHub{threads: makeThreads(120, base)}
		useGitHub(t, client, gh)

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}

		gh.requests.Store(0)
		// Remove thread 2 (inside page 1) and add a new thread 999 on top so head changes.
		gh.threads = append([]fakeThread{{ID: "999", Title: "New", UpdatedAt: base.Add(time.Minute)}}, gh.threads[0])
		gh.threads = append(gh.threads, makeThreads(120, base)[2:]...)

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}
		if got := gh.requests.Load(); got != 2 {
			t.Fatalf("expected 2 requests (no full sweep), got %d", got)
		}
		exists, err := model.Query[models.Notification]().WhereEq("id", "2").Exists(client.Context())
		if err != nil || exists {
			t.Fatalf("expected thread 2 to be deleted, exists=%v err=%v", exists, err)
		}
	})

	t.Run("deletion on later page triggers full sweep via count mismatch", func(t *testing.T) {
		client := tests.New(t)
		gh := &fakeGitHub{threads: makeThreads(120, base)}
		useGitHub(t, client, gh)

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}

		gh.requests.Store(0)
		// Remove thread 110 (on page 3).
		filtered := gh.threads[:0]
		for _, th := range gh.threads {
			if th.ID != "110" {
				filtered = append(filtered, th)
			}
		}
		gh.threads = filtered

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}
		exists, err := model.Query[models.Notification]().WhereEq("id", "110").Exists(client.Context())
		if err != nil || exists {
			t.Fatalf("expected thread 110 to be deleted by sweep, exists=%v err=%v", exists, err)
		}
	})

	t.Run("tie on updated_at across page boundary is not deleted", func(t *testing.T) {
		client := tests.New(t)
		threads := makeThreads(60, base)
		tieTime := base.Add(-49 * time.Minute)
		threads[49].UpdatedAt = tieTime
		threads[50].UpdatedAt = tieTime
		gh := &fakeGitHub{threads: threads}
		useGitHub(t, client, gh)

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}

		// Add a new thread on top so page 1 is fetched and stops early at known threads.
		gh.threads = append([]fakeThread{{ID: "999", Title: "New", UpdatedAt: base.Add(time.Minute)}}, gh.threads...)
		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}

		exists, err := model.Query[models.Notification]().WhereEq("id", "51").Exists(client.Context())
		if err != nil || !exists {
			t.Fatalf("expected tied thread 51 to remain, exists=%v err=%v", exists, err)
		}
	})

	t.Run("empty upstream clears table and mid-sync error preserves rows", func(t *testing.T) {
		client := tests.New(t)
		gh := &fakeGitHub{threads: makeThreads(60, base)}
		useGitHub(t, client, gh)

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}

		// Error on page 2 during full sweep must not delete anything.
		gh.failPage = 2
		if err := (jobs.SyncNotifications{Full: true}).Handle(client.Context()); err == nil {
			t.Fatal("expected error on page 2")
		}
		n, err := model.Query[models.Notification]().Count(client.Context())
		if err != nil || n != 60 {
			t.Fatalf("expected 60 rows preserved on error, got %d (err=%v)", n, err)
		}

		// Empty upstream clears all rows.
		gh.failPage = 0
		gh.threads = nil
		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}
		n, err = model.Query[models.Notification]().Count(client.Context())
		if err != nil || n != 0 {
			t.Fatalf("expected 0 rows when upstream empty, got %d (err=%v)", n, err)
		}
	})

	t.Run("missing last page link still deletes a later-page thread", func(t *testing.T) {
		client := tests.New(t)
		gh := &fakeGitHub{threads: makeThreads(120, base), omitLastLink: true}
		useGitHub(t, client, gh)

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}

		filtered := gh.threads[:0]
		for _, th := range gh.threads {
			if th.ID != "110" {
				filtered = append(filtered, th)
			}
		}
		gh.threads = filtered

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}
		exists, err := model.Query[models.Notification]().WhereEq("id", "110").Exists(client.Context())
		if err != nil || exists {
			t.Fatalf("expected thread 110 to be deleted without rel=last, exists=%v err=%v", exists, err)
		}
	})

	t.Run("stores titles longer than 255 characters", func(t *testing.T) {
		client := tests.New(t)
		title := strings.Repeat("a", 256)
		gh := &fakeGitHub{threads: []fakeThread{{ID: "1", Title: title, UpdatedAt: base}}}
		useGitHub(t, client, gh)

		if err := (jobs.SyncNotifications{}).Handle(client.Context()); err != nil {
			t.Fatal(err)
		}

		row, err := model.Query[models.Notification]().WhereEq("id", "1").First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		if row.SubjectTitle != title {
			t.Fatalf("expected 256-character title to persist, got %d characters", len(row.SubjectTitle))
		}
	})
}
