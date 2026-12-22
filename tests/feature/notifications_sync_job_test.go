package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/model"

	"app/github"
	"app/jobs"
	"app/models"
	"app/services"
	"app/tests"
)

func TestSyncNotificationsJobStoresUnreadThreads(t *testing.T) {
	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(2, time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC))}
	srv := gh.server(t)
	services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL))

	client.Attempt(jobs.SyncNotifications{}).AssertSucceeded()

	n, err := model.Query[models.Notification]().Count(client.Context())
	if err != nil || n != 2 {
		t.Fatalf("expected 2 rows, got %d (err=%v)", n, err)
	}
}
