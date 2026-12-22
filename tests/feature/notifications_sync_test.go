package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/model"

	"app/actions"
	"app/github"
	"app/models"
	"app/services"
	"app/tests"
)

type fakeThread struct {
	ID        string
	Title     string
	UpdatedAt time.Time
}

type fakeGitHub struct {
	threads      []fakeThread
	requests     atomic.Int64
	failPage     int
	omitLastLink bool
}

func (f *fakeGitHub) server(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)

		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		if perPage < 1 {
			perPage = 50
		}

		if f.failPage > 0 && page == f.failPage {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}

		sorted := make([]fakeThread, len(f.threads))
		copy(sorted, f.threads)
		sort.SliceStable(sorted, func(i, j int) bool {
			return sorted[i].UpdatedAt.After(sorted[j].UpdatedAt)
		})

		total := len(sorted)
		lastPage := max(1, (total+perPage-1)/perPage)
		start := (page - 1) * perPage
		end := min(start+perPage, total)

		var pageItems []fakeThread
		if start < total {
			pageItems = sorted[start:end]
		}

		var links []string
		if page < lastPage {
			links = append(links, fmt.Sprintf(`<http://%s/notifications?page=%d&per_page=%d>; rel="next"`, r.Host, page+1, perPage))
			if !f.omitLastLink {
				links = append(links, fmt.Sprintf(`<http://%s/notifications?page=%d&per_page=%d>; rel="last"`, r.Host, lastPage, perPage))
			}
		}
		if len(links) > 0 {
			w.Header().Set("Link", strings.Join(links, ", "))
		}

		payload := make([]map[string]any, len(pageItems))
		for i, th := range pageItems {
			payload[i] = map[string]any{
				"id":         th.ID,
				"reason":     "mention",
				"unread":     true,
				"updated_at": th.UpdatedAt.UTC().Format(time.RFC3339),
				"subject": map[string]any{
					"title": th.Title,
					"type":  "Issue",
					"url":   "https://api.github.com/repos/acme/app/issues/" + th.ID,
				},
				"repository": map[string]any{
					"full_name": "acme/app",
					"html_url":  "https://github.com/acme/app",
					"private":   false,
					"owner": map[string]any{
						"avatar_url": "https://avatars.githubusercontent.com/u/1",
					},
				},
			}
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func makeThreads(n int, base time.Time) []fakeThread {
	out := make([]fakeThread, n)
	for i := range n {
		out[i] = fakeThread{
			ID:        strconv.Itoa(i + 1),
			Title:     fmt.Sprintf("Thread %d", i+1),
			UpdatedAt: base.Add(-time.Duration(i) * time.Minute),
		}
	}
	return out
}

func TestSyncNotifications(t *testing.T) {
	base := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

	t.Run("first sync stores all pages and second sync costs 1 request", func(t *testing.T) {
		client := tests.New(t)
		gh := &fakeGitHub{threads: makeThreads(120, base)}
		srv := gh.server(t)
		services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL))

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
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
		if err := actions.SyncNotifications(client.Context(), false); err != nil {
			t.Fatal(err)
		}
		if got := gh.requests.Load(); got != 1 {
			t.Fatalf("expected 1 request on steady state, got %d", got)
		}
	})

	t.Run("new thread on top costs 2 requests and existing thread activity updates without duplicate", func(t *testing.T) {
		client := tests.New(t)
		gh := &fakeGitHub{threads: makeThreads(60, base)}
		srv := gh.server(t)
		services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL))

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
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

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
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
		srv := gh.server(t)
		services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL))

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
			t.Fatal(err)
		}

		gh.requests.Store(0)
		// Remove thread 2 (inside page 1) and add a new thread 999 on top so head changes.
		gh.threads = append([]fakeThread{{ID: "999", Title: "New", UpdatedAt: base.Add(time.Minute)}}, gh.threads[0])
		gh.threads = append(gh.threads, makeThreads(120, base)[2:]...)

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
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
		srv := gh.server(t)
		services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL))

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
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

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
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
		srv := gh.server(t)
		services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL))

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
			t.Fatal(err)
		}

		// Add a new thread on top so page 1 is fetched and stops early at known threads.
		gh.threads = append([]fakeThread{{ID: "999", Title: "New", UpdatedAt: base.Add(time.Minute)}}, gh.threads...)
		if err := actions.SyncNotifications(client.Context(), false); err != nil {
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
		srv := gh.server(t)
		services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL))

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
			t.Fatal(err)
		}

		// Error on page 2 during full sweep must not delete anything.
		gh.failPage = 2
		if err := actions.SyncNotifications(client.Context(), true); err == nil {
			t.Fatal("expected error on page 2")
		}
		n, err := model.Query[models.Notification]().Count(client.Context())
		if err != nil || n != 60 {
			t.Fatalf("expected 60 rows preserved on error, got %d (err=%v)", n, err)
		}

		// Empty upstream clears all rows.
		gh.failPage = 0
		gh.threads = nil
		if err := actions.SyncNotifications(client.Context(), false); err != nil {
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
		srv := gh.server(t)
		services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL))

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
			t.Fatal(err)
		}

		filtered := gh.threads[:0]
		for _, th := range gh.threads {
			if th.ID != "110" {
				filtered = append(filtered, th)
			}
		}
		gh.threads = filtered

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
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
		srv := gh.server(t)
		services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL))

		if err := actions.SyncNotifications(client.Context(), false); err != nil {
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
