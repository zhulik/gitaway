package feature_test

import (
	"testing"

	"go.laravel.com/broadcasttest"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/events"
	"app/models"
	"app/tests"
)

func mergeBody(ids ...string) map[string]any {
	return map[string]any{"notificationIds": ids}
}

func pullRequestThreads() []fakeThread {
	return []fakeThread{
		{ID: "1", Title: "Open pull request", UpdatedAt: base, Type: "PullRequest"},
		{ID: "2", Title: "Other pull request", UpdatedAt: base, Type: "PullRequest"},
	}
}

func siblingPullRequest(id, pull string) func(*models.Notification) {
	return func(notification *models.Notification) {
		url := "https://api.github.com/repos/acme/app/pulls/" + pull
		state := models.StateOpen
		draft := false
		notification.ID = id
		notification.SubjectType = models.SubjectPullRequest
		notification.SubjectTitle = "Open pull request"
		notification.SubjectURL = &url
		notification.SubjectState = &state
		notification.Draft = &draft
		notification.HTMLURL = "https://github.com/acme/app/pull/" + pull
		notification.Repository = "acme/app"
	}
}

func TestMergingAPullRequestDismissesEveryNotificationForIt(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: pullRequestThreads()}
	useGitHub(t, client, gh)
	syncNow(t, client, false)
	client.Create(factories.Notification, siblingPullRequest("99", "1"))

	client.PostJSON("/pull-request-merges", mergeBody("1")).AssertRedirect("/")

	assertVisible(t, client, "2")

	if gh.called("PUT /repos/acme/app/pulls/1/merge") != 1 {
		t.Errorf("GitHub merges %v", gh.calls)
	}

	if len(gh.mergeMethods) != 1 || gh.mergeMethods[0] != "merge" {
		t.Errorf("merge methods %v, want [merge]", gh.mergeMethods)
	}
}

func TestMergeIsRejectedWhenTheNotificationCannotBeMerged(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		thread fakeThread
	}{
		{"issue", fakeThread{ID: "1", UpdatedAt: base, Type: "Issue"}},
		{"closed pull request", fakeThread{ID: "1", UpdatedAt: base, Type: "PullRequest", State: "closed"}},
		{"merged pull request", fakeThread{ID: "1", UpdatedAt: base, Type: "PullRequest", State: "closed", Merged: true}},
		{"draft pull request", fakeThread{ID: "1", UpdatedAt: base, Type: "PullRequest", Draft: true}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := tests.New(t)
			gh := &fakeGitHub{threads: []fakeThread{test.thread}}
			useGitHub(t, client, gh)
			syncNow(t, client, false)

			response := client.PostJSON("/pull-request-merges", mergeBody("1")).AssertRedirect("/")

			assertVisible(t, client, "1")

			if response.Flash[string]("error") == "" {
				t.Error("the page shows no error")
			}

			if len(gh.mergeMethods) != 0 {
				t.Errorf("GitHub merge was attempted: %v", gh.mergeMethods)
			}
		})
	}
}

func TestMergeIsRejectedWhenDraftIsUnknown(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{})

	created := client.Create(factories.Notification, siblingPullRequest("1", "1"))

	_, err := model.Query[models.Notification]().
		WhereEq("id", created.ID).
		Update(client.Context(), db.Values{"draft": nil})
	if err != nil {
		t.Fatal(err)
	}

	response := client.PostJSON("/pull-request-merges", mergeBody(created.ID)).AssertRedirect("/")

	assertVisible(t, client, created.ID)

	if response.Flash[string]("error") == "" {
		t.Error("the page shows no error")
	}
}

func TestAFailedMergeKeepsTheNotifications(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: pullRequestThreads()[:1], failMerges: []string{"1"}}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	response := client.PostJSON("/pull-request-merges", mergeBody("1")).AssertRedirect("/")

	assertVisible(t, client, "1")

	if response.Flash[string]("error") == "" {
		t.Error("the page shows no error")
	}
}

func TestAMergeThatGitHubDoesNotCompleteKeepsTheNotifications(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: pullRequestThreads()[:1], mergeWithoutMerging: []string{"1"}}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	response := client.PostJSON("/pull-request-merges", mergeBody("1")).AssertRedirect("/")

	assertVisible(t, client, "1")

	if response.Flash[string]("error") == "" {
		t.Error("the page shows no error")
	}

	if gh.called("PUT /repos/acme/app/pulls/1/merge") != 1 {
		t.Errorf("GitHub merges %v", gh.calls)
	}
}

func TestAnAlreadyMergedPullRequestDismissesItsNotifications(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: pullRequestThreads()[:1]}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	gh.threads[0].Merged = true
	gh.threads[0].State = "closed"

	client.PostJSON("/pull-request-merges", mergeBody("1")).AssertRedirect("/")

	assertVisible(t, client)
}

func TestGitHubAlreadyMergedDismissesTheNotifications(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: pullRequestThreads()[:1], alreadyMerged: []string{"1"}}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	client.PostJSON("/pull-request-merges", mergeBody("1")).AssertRedirect("/")

	assertVisible(t, client)

	if gh.called("PUT /repos/acme/app/pulls/1/merge") != 1 {
		t.Errorf("GitHub merges %v", gh.calls)
	}
}

func TestBatchMergeMergesEachOpenPullRequest(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: pullRequestThreads()}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	client.PostJSON("/pull-request-merges", mergeBody("1", "2")).AssertRedirect("/")

	assertVisible(t, client)

	if len(gh.mergeMethods) != 2 {
		t.Errorf("merge methods %v, want two merges", gh.mergeMethods)
	}
}

func TestBatchMergeStopsAtTheFirstFailure(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{
		threads: []fakeThread{
			{ID: "1", Title: "First", UpdatedAt: base, Type: "PullRequest"},
			{ID: "2", Title: "Second", UpdatedAt: base, Type: "PullRequest"},
			{ID: "3", Title: "Third", UpdatedAt: base, Type: "PullRequest"},
		},
		failMerges: []string{"2"},
	}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	response := client.PostJSON("/pull-request-merges", mergeBody("1", "2", "3")).AssertRedirect("/")

	assertVisible(t, client, "2", "3")

	if response.Flash[string]("error") == "" {
		t.Error("the page shows no error")
	}

	if len(gh.mergeMethods) != 2 {
		t.Errorf("merge attempts %v, want to stop after the second", gh.mergeMethods)
	}
}

func TestBatchMergeOfTheSamePullRequestMergesOnce(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: pullRequestThreads()[:1]}
	useGitHub(t, client, gh)
	syncNow(t, client, false)
	sibling := client.Create(factories.Notification, siblingPullRequest("99", "1"))

	client.PostJSON("/pull-request-merges", mergeBody("1", sibling.ID)).AssertRedirect("/")

	assertVisible(t, client)

	if len(gh.mergeMethods) != 1 {
		t.Errorf("merge methods %v, want one merge", gh.mergeMethods)
	}
}

func TestMergeRequiresNotificationIDs(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.From("/").PostJSON("/pull-request-merges", mergeBody()).AssertInvalid("notificationIds")
}

func TestMergeRejectsAMissingNotification(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{})

	response := client.PostJSON("/pull-request-merges", mergeBody("gone")).AssertRedirect("/")

	if response.Flash[string]("error") == "" {
		t.Error("the page shows no error")
	}
}

func TestMergeStopsWhenGitHubReportsThePullRequestClosed(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: pullRequestThreads()[:1]}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	gh.threads[0].State = "closed"

	response := client.PostJSON("/pull-request-merges", mergeBody("1")).AssertRedirect("/")

	assertVisible(t, client, "1")

	if response.Flash[string]("error") == "" {
		t.Error("the page shows no error")
	}

	if len(gh.mergeMethods) != 0 {
		t.Errorf("GitHub merge was attempted: %v", gh.mergeMethods)
	}
}

func TestMergeKeepsTheNotificationsWhenTheSubjectLookupFails(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: pullRequestThreads()[:1]}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	gh.failSubjects = true

	response := client.PostJSON("/pull-request-merges", mergeBody("1")).AssertRedirect("/")

	assertVisible(t, client, "1")

	if response.Flash[string]("error") == "" {
		t.Error("the page shows no error")
	}
}

func TestMergingBroadcastsTheInboxChange(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: pullRequestThreads()[:1]}
	useGitHub(t, client, gh)
	broadcasts := broadcasttest.New(client)
	syncNow(t, client, false)

	client.PostJSON("/pull-request-merges", mergeBody("1")).AssertRedirect("/")

	broadcasts.AssertBroadcasted[events.NotificationsChanged]()
}

func TestTriageStoresWhetherAPullRequestIsADraft(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: []fakeThread{
		{ID: "1", UpdatedAt: base, Type: "PullRequest", Draft: true},
		{ID: "2", UpdatedAt: base, Type: "Issue"},
	}})

	syncNow(t, client, false)

	client.AssertDatabaseHas("notifications", db.Values{"id": "1", "draft": true})
	client.AssertDatabaseHas("notifications", db.Values{"id": "2", "draft": nil})
}

func TestAPullRequestWithoutDraftIsTriagedAgain(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: []fakeThread{{ID: "1", UpdatedAt: base, Type: "PullRequest", Draft: true}}}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	_, err := model.Query[models.Notification]().WhereEq("id", "1").Update(client.Context(), db.Values{"draft": nil})
	if err != nil {
		t.Fatal(err)
	}

	gh.threads[0].Draft = false

	syncNow(t, client, false)

	client.AssertDatabaseHas("notifications", db.Values{"id": "1", "draft": false})
}
