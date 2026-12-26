package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
	"app/workflows"
	"go.laravel.com/workflowtest"
)

func TestSyncStoresWhoOpenedTheSubject(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: []fakeThread{
		{ID: "1", UpdatedAt: base, AuthorID: 7},
		{ID: "2", UpdatedAt: base, Type: "CheckSuite"},
	}})

	syncNow(t, client, false)

	assertVisible(t, client, "1", "2")
	client.AssertDatabaseHas("notifications", db.Values{
		"id":            "1",
		"author_id":     7,
		"author_login":  "user-7",
		"subject_state": "open",
	})
	client.AssertDatabaseHas("notifications", db.Values{"id": "2", "author_id": nil})
	client.Get("/").AssertProp("viewerId", viewerID)
}

func TestIgnoringAnAuthorAppliesToOldAndNewThreads(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(3, base)}
	gh.threads[2].AuthorID = 8
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	client.PostJSON("/ignored-authors", map[string]any{"notificationId": "1"}).AssertRedirect("/")
	assertVisible(t, client, "3")

	gh.threads = append(gh.threads, fakeThread{ID: "9", UpdatedAt: base.Add(time.Hour), Reason: "review_requested"})

	syncNow(t, client, false)

	assertVisible(t, client, "3")
	client.AssertDatabaseCount("notifications", 1)

	if gh.called("DELETE /notifications/threads/9") != 1 {
		t.Error("the new thread was not marked done")
	}
}

func TestIgnoringAnAuthorNeedsANotificationID(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.From("/").PostJSON("/ignored-authors", map[string]any{}).AssertInvalid("notificationId")
}

func TestIgnoringTheSameAuthorTwiceKeepsOneIgnore(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{})

	authorID := int64(7)
	login := "user-7"
	first := client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "1"
		n.AuthorID = &authorID
		n.AuthorLogin = &login
	})
	second := client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "2"
		n.AuthorID = &authorID
		n.AuthorLogin = &login
	})

	client.PostJSON("/ignored-authors", map[string]any{"notificationId": first.ID}).AssertRedirect("/")

	_, err := model.Query[models.Notification]().WhereEq("id", second.ID).Update(client.Context(), db.Values{
		"dismissed_at": nil,
	})
	if err != nil {
		t.Fatal(err)
	}

	client.PostJSON("/ignored-authors", map[string]any{"notificationId": second.ID}).AssertRedirect("/")

	client.AssertDatabaseCount("ignored_authors", 1)
}

func TestUnignoringAMissingAuthorIsNotFound(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Delete("/ignored-authors/999").AssertNotFound()
}

func TestUnignoringAnAuthor(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	author := models.IgnoredAuthor{GitHubID: 7, Login: "dependabot[bot]"}

	err := model.Create(client.Context(), &author)
	if err != nil {
		t.Fatal(err)
	}

	client.From("/settings").
		Delete(client.Route("ignored-authors.destroy", &author)).
		AssertRedirect("/settings")

	client.AssertModelMissing(&author)
}

func TestIgnoringIsRejectedForYourselfAndUnknownAuthors(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: []fakeThread{
		{ID: "1", UpdatedAt: base, AuthorID: viewerID},
		{ID: "2", UpdatedAt: base, Type: "CheckSuite"},
	}})
	syncNow(t, client, false)

	for _, id := range []string{"1", "2", "gone"} {
		response := client.PostJSON("/ignored-authors", map[string]any{"notificationId": id}).AssertRedirect("/")
		if response.Flash[string]("error") == "" {
			t.Errorf("ignoring the author of %s showed no error", id)
		}
	}

	client.AssertDatabaseEmpty("ignored_authors")
	assertVisible(t, client, "1", "2")
}

func TestAnIgnoredAuthorLoginIsRefreshedOnTheNextLookup(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: []fakeThread{
		{ID: "1", UpdatedAt: base, AuthorID: 7, AuthorLogin: "old-login"},
	}}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	client.PostJSON("/ignored-authors", map[string]any{"notificationId": "1"}).AssertRedirect("/")
	client.Get("/settings").AssertProp("ignoredAuthors.0.login", "old-login")

	gh.threads = []fakeThread{
		{ID: "2", UpdatedAt: base.Add(time.Hour), AuthorID: 7, AuthorLogin: "new-login"},
	}

	syncNow(t, client, false)

	client.Get("/settings").AssertProp("ignoredAuthors.0.login", "new-login")
	assertVisible(t, client)
}

func TestTeamMentionsSurviveTheMergedRule(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: []fakeThread{
		{ID: "1", UpdatedAt: base, Type: "PullRequest", Reason: "team_mention", State: "closed", Merged: true},
		{ID: "2", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed", State: "closed", Merged: true},
	}})
	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true})

	syncNow(t, client, false)

	assertVisible(t, client, "1")
}

func TestAFailedViewerLookupDoesNotFailTheSync(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: makeThreads(1, base), failViewer: true})

	syncNow(t, client, false)

	assertVisible(t, client, "1")
	client.Get("/").AssertProp("viewerId", nil)
}

func TestAnUnavailableSubjectStaysVisible(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: makeThreads(1, base), missingSubjects: []string{"1"}})

	syncNow(t, client, false)

	assertVisible(t, client, "1")
	client.AssertDatabaseHas("notifications", db.Values{"id": "1", "author_id": nil})
}

func TestAFailedLookupIsRetriedByTheNextSync(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(1, base), failSubjects: true}
	useGitHub(t, client, gh)

	syncNow(t, client, false)
	assertVisible(t, client)

	gh.failSubjects = false

	syncNow(t, client, false)
	assertVisible(t, client, "1")
}

func TestLookupsAreCappedPerSync(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(230, base)}
	useGitHub(t, client, gh)

	syncNow(t, client, false)
	client.Get("/").AssertPropCount("notifications", 200).AssertProp("pendingCount", 30)

	syncNow(t, client, false)
	client.Get("/").AssertPropCount("notifications", 230).AssertProp("pendingCount", 0)
}

func TestRowsFromBeforeTriageAreBackfilled(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(1, base)}
	useGitHub(t, client, gh)
	client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "1"
		n.GitHubUpdatedAt = base
		n.TriagedAt = nil
	})

	syncNow(t, client, false)

	client.AssertDatabaseHas("notifications", db.Values{"id": "1", "author_id": 100})
	gh.requests.Store(0)
	syncNow(t, client, false)

	if got := gh.requests.Load(); got != 1 {
		t.Errorf("the sync after the backfill cost %d requests, want 1", got)
	}
}

func mergedThreads() []fakeThread {
	return []fakeThread{
		{ID: "1", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed", State: "closed", Merged: true},
		{ID: "2", UpdatedAt: base, Type: "PullRequest", Reason: "review_requested", State: "closed", Merged: true},
		{ID: "3", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed", State: "closed"},
		{ID: "4", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed"},
	}
}

func TestMergedPullRequestsAreKeptByDefault(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: mergedThreads()})

	syncNow(t, client, false)
	client.Attempt(jobs.DismissFinishedPullRequests{}).AssertSucceeded()

	assertVisible(t, client, "1", "2", "3", "4")
}

func TestSyncSkipsMergedPullRequestsWhenEnabled(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: mergedThreads()}
	useGitHub(t, client, gh)
	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true}).AssertRedirect("/settings")

	syncNow(t, client, false)

	assertVisible(t, client, "2", "3", "4")

	if gh.called("DELETE /notifications/threads/1") != 1 {
		t.Error("the merged pull request was not marked done")
	}
}

func TestEnablingTheMergedRuleCleansTheList(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: mergedThreads()}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	gh.threads[3].Merged = true

	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true}).AssertRedirect("/settings")

	assertVisible(t, client, "2", "3")
	client.Get("/settings").AssertProp("settings.dismissMergedPullRequests", true)
}

func TestTheFullSyncCatchesALaterMerge(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: mergedThreads()[3:]}
	useGitHub(t, client, gh)
	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true})
	syncNow(t, client, false)
	assertVisible(t, client, "4")

	gh.threads[0].Merged = true

	client.Travel(30 * time.Minute)
	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	assertVisible(t, client)
}

func TestReadMergedPullRequestsLeaveTheGitHubInbox(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: []fakeThread{
		{ID: "1", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed", Merged: true, Read: true},
		{ID: "2", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed", Read: true},
		{ID: "3", UpdatedAt: base, Type: "PullRequest", Reason: "review_requested", Merged: true, Read: true},
		{ID: "4", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed", Merged: true, Done: true},
		{ID: "5", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed", Merged: true, Read: true},
	}, missingSubjects: []string{"5"}}
	useGitHub(t, client, gh)

	client.Post("/notifications/sync", nil)

	if gh.called("DELETE") != 0 {
		t.Fatal("threads were marked done while the rule was off")
	}

	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true})

	if gh.called("DELETE /notifications/threads/1") != 1 || gh.called("DELETE") != 1 {
		t.Errorf("only thread 1 should be marked done, got %v", gh.calls)
	}
}

func TestRefreshMarksReadMergedPullRequestsDone(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{}
	useGitHub(t, client, gh)
	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true})

	gh.threads = []fakeThread{{
		ID:        "1",
		UpdatedAt: base,
		Type:      "PullRequest",
		Reason:    "subscribed",
		Merged:    true,
		Read:      true,
	}}

	client.Travel(30 * time.Minute)
	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	if gh.called("DELETE /notifications/threads/1") != 1 {
		t.Error("the read merged pull request was not marked done")
	}
}

func TestAMergeIsFoundOnceItsRepositoryBecomesReadable(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: mergedThreads()[:1], missingSubjects: []string{"1"}}
	useGitHub(t, client, gh)
	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true})
	syncNow(t, client, false)
	assertVisible(t, client, "1")

	gh.missingSubjects = nil

	client.Attempt(jobs.DismissFinishedPullRequests{}).AssertSucceeded()

	assertVisible(t, client)
}

func TestClosedPullRequestsLeaveOnlyWhenTheirRuleIsOn(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: []fakeThread{
		{ID: "1", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed", State: "closed"},
		{ID: "2", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed", State: "closed", Merged: true},
		{ID: "3", UpdatedAt: base, Type: "PullRequest", Reason: "assign", State: "closed"},
		{ID: "4", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed"},
		{ID: "5", UpdatedAt: base, Type: "Issue", Reason: "subscribed", State: "closed"},
		{ID: "6", UpdatedAt: base, Type: "PullRequest", Reason: "subscribed", State: "closed", Read: true},
	}}
	useGitHub(t, client, gh)
	syncNow(t, client, false)
	assertVisible(t, client, "1", "2", "3", "4", "5")

	client.PutJSON("/settings", map[string]any{"dismissClosedPullRequests": true}).AssertRedirect("/settings")

	assertVisible(t, client, "2", "3", "4", "5")

	if gh.called("DELETE /notifications/threads/1") != 1 ||
		gh.called("DELETE /notifications/threads/6") != 1 ||
		gh.called("DELETE") != 2 {
		t.Errorf("only threads 1 and 6 should be marked done, got %v", gh.calls)
	}

	gh.threads = append(gh.threads, fakeThread{
		ID:        "7",
		UpdatedAt: base.Add(time.Minute),
		Type:      "PullRequest",
		Reason:    "subscribed",
		State:     "closed",
	})

	syncNow(t, client, false)
	assertVisible(t, client, "2", "3", "4", "5")
}
