package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/workflow"
	"go.laravel.com/workflowtest"

	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
	"app/workflows"
)

func TestSyncRecordsImportedThreads(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: makeThreads(2, base)})

	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	sync := latestSync(t, client)
	if sync.Status != models.SyncSucceeded || !sync.Full {
		t.Fatalf("sync = %+v, want a succeeded full run", sync)
	}

	if got := sync.Details.V.Imported; len(got) != 2 {
		t.Fatalf("imported %v, want 2 threads", got)
	}
}

func TestEmptyIncrementalSuccessIsDiscarded(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: makeThreads(1, base)})
	syncNow(t, client, false)
	client.AssertDatabaseCount("notification_syncs", 1)

	syncNow(t, client, false)

	client.AssertDatabaseCount("notification_syncs", 1)
}

func TestEmptyFullSweepIsKept(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: makeThreads(1, base)})
	syncNow(t, client, false)

	client.Travel(30 * time.Minute)
	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	client.AssertDatabaseCount("notification_syncs", 2)

	sync := latestSync(t, client)
	if !sync.Full || sync.Status != models.SyncSucceeded {
		t.Fatalf("sync = %+v, want a kept empty full sweep", sync)
	}

	if sync.Details.V.Worked() {
		t.Fatalf("empty sweep recorded work: %+v", sync.Details.V)
	}
}

func TestFailedSyncsAreKept(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: makeThreads(60, base), failPage: 1})

	workflowtest.Start(client, workflows.SyncNotifications{}).AssertFailed()

	sync := latestSync(t, client)
	if sync.Status != models.SyncFailed || sync.FinishedAt == nil || sync.Error == nil || *sync.Error == "" {
		t.Fatalf("sync = %+v, want a kept failure", sync)
	}
}

func TestStartOncePreventsDuplicateSyncs(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	queuetest.New(client)
	useGitHub(t, client, &fakeGitHub{threads: makeThreads(1, base)})

	started1, err := workflow.StartOnce(client.Context(), workflows.NotificationsSyncKey, workflows.SyncNotifications{})
	if err != nil {
		t.Fatal(err)
	}

	if started1.Outcome != workflow.StartedNew {
		t.Fatalf("outcome = %v, want StartedNew", started1.Outcome)
	}

	started2, err := workflow.StartOnce(client.Context(), workflows.NotificationsSyncKey, workflows.SyncNotifications{})
	if err != nil {
		t.Fatal(err)
	}

	if started2.Outcome != workflow.StartedExisting {
		t.Fatalf("outcome = %v, want StartedExisting", started2.Outcome)
	}

	if started2.ID != started1.ID {
		t.Fatalf("ID = %s, want %s", started2.ID, started1.ID)
	}
}

func TestLeftoverTriageOnlyIsRecorded(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(1, base), failSubjects: true}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	gh.failSubjects = false

	syncNow(t, client, false)

	sync := latestSync(t, client)
	if sync.Status != models.SyncSucceeded || sync.Full {
		t.Fatalf("sync = %+v, want a kept incremental triage run", sync)
	}

	if sync.Details.V.Worked() {
		t.Fatalf("triage-only run recorded fetch work: %+v", sync.Details.V)
	}

	assertVisible(t, client, "1")
}

func TestScheduledSyncSkipsWhenTheLastRunJustFinished(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	useGitHub(t, client, &fakeGitHub{threads: makeThreads(1, base)})

	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()
	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	client.AssertDatabaseCount("notification_syncs", 1)
}

func TestRefreshIgnoresTheSkipAndAlwaysSweeps(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(1, base)}
	useGitHub(t, client, gh)
	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	gh.requests.Store(0)
	client.From("/").Post("/notifications/sync", nil).AssertRedirect("/")

	client.AssertDatabaseCount("notification_syncs", 2)

	sync := latestSync(t, client)
	if !sync.Full {
		t.Fatal("refresh did not record a full sweep")
	}

	if got := gh.requests.Load(); got < 1 {
		t.Fatal("refresh did not talk to GitHub")
	}
}

func TestFailedFullSweepStillCountsForTheThirtyMinuteClock(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(1, base), failPage: 1}
	useGitHub(t, client, gh)

	workflowtest.Start(client, workflows.SyncNotifications{}).AssertFailed()

	failed := latestSync(t, client)
	if !failed.Full || failed.Status != models.SyncFailed {
		t.Fatalf("sync = %+v, want a failed full sweep", failed)
	}

	gh.failPage = 0

	client.Travel(11 * time.Second)
	gh.requests.Store(0)
	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	sync := latestSync(t, client)
	if sync.Full {
		t.Fatal("the next scheduled run swept again before 30 minutes")
	}

	if got := gh.requests.Load(); got != 2 {
		t.Fatalf("incremental catch-up cost %d requests, want 2", got)
	}

	client.Travel(30 * time.Minute)
	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	if !latestSync(t, client).Full {
		t.Fatal("a full sweep did not run after 30 minutes")
	}
}

func TestCleanupRunsAfterASyncThatChangedTheInbox(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: mergedThreads()}
	useGitHub(t, client, gh)
	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true})

	syncNow(t, client, false)

	sync := latestSync(t, client)
	if len(sync.Details.V.Dismissed) == 0 {
		t.Fatal("cleanup did not record dismissed threads")
	}

	if gh.called("DELETE /notifications/threads/1") != 1 {
		t.Errorf("this run's dismissal was not marked done, got %v", gh.calls)
	}

	if len(sync.Details.V.MarkedDone) == 0 {
		t.Fatal("markedDone was empty")
	}
}

func TestQuietThirtyMinuteFullSyncStillCleansUp(t *testing.T) {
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

	sync := latestSync(t, client)
	if !sync.Full {
		t.Fatal("the 30-minute run was not a full sweep")
	}

	if len(sync.Details.V.Dismissed) == 0 {
		t.Fatal("quiet full sync did not clean up")
	}
}

func TestEmptyRefreshDoesNotCleanUp(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: mergedThreads()[3:]}
	useGitHub(t, client, gh)
	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true})
	syncNow(t, client, false)
	assertVisible(t, client, "4")

	gh.threads[0].Merged = true

	client.Post("/notifications/sync", nil)

	assertVisible(t, client, "4")
}

func TestEnablingACleanupRuleDoesNotWriteASyncRow(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: mergedThreads()}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	before, err := model.Query[models.NotificationSync]().Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true}).AssertRedirect("/settings")

	after, err := model.Query[models.NotificationSync]().Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	if after != before {
		t.Fatalf("settings cleanup wrote a sync row: before=%d after=%d", before, after)
	}

	assertVisible(t, client, "2", "3", "4")
}

func TestSyncMarksOnlyItsOwnDismissalsDone(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: mergedThreads()}
	useGitHub(t, client, gh)
	syncNow(t, client, false)
	queued := queuetest.New(client)

	client.DeleteJSON("/notifications", dismissBody("2")).AssertRedirect("/")
	queued.AssertPushed[jobs.FlushGitHubWrites]()

	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true})
	client.Travel(30 * time.Minute)
	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	sync := latestSync(t, client)
	for _, id := range sync.Details.V.Dismissed {
		if id == "2" {
			t.Fatal("the sync claimed a user Done leftover")
		}
	}

	for _, id := range sync.Details.V.MarkedDone {
		if id == "2" {
			t.Fatal("the sync marked a user Done leftover as its own")
		}
	}

	if gh.called("DELETE /notifications/threads/1") != 1 {
		t.Errorf("this run's dismissal was not marked done, got %v", gh.calls)
	}
}

func TestNotificationSyncsArePrunedAfterSevenDays(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	old := client.Create(factories.NotificationSync, func(sync *models.NotificationSync) {
		started := client.Now().Add(-8 * 24 * time.Hour)
		finished := started.Add(time.Second)
		sync.StartedAt = started
		sync.FinishedAt = &finished
	})
	kept := client.Create(factories.NotificationSync)

	err := jobs.PruneNotificationSyncs(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.AssertModelMissing(&old)
	client.AssertModelExists(&kept)
}

func TestSyncHistoryPages(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	sync := client.Create(factories.NotificationSync, func(row *models.NotificationSync) {
		row.Full = true
		row.Details = db.NewJSON(models.NotificationSyncDetails{
			Imported:   []string{"11"},
			Updated:    []string{},
			Removed:    []string{},
			Dismissed:  []string{"12"},
			MarkedDone: []string{"12"},
		})
	})

	client.Get("/syncs").
		AssertOK().
		AssertInertia("Syncs/Index").
		AssertPropCount("syncs.data", 1).
		AssertProp("syncs.data.0.id", sync.ID).
		AssertProp("syncs.data.0.full", true).
		AssertProp("syncs.data.0.imported", 1).
		AssertProp("syncs.data.0.dismissed", 1)

	client.Get(client.Route("syncs.show", &sync)).
		AssertOK().
		AssertInertia("Syncs/Show").
		AssertProp("sync.id", sync.ID).
		AssertProp("sync.details.imported.0", "11").
		AssertProp("sync.details.markedDone.0", "12")
}

func TestSyncHistoryPaginates(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	client.CreateMany(26, factories.NotificationSync)

	client.Get("/syncs").
		AssertOK().
		AssertInertia("Syncs/Index").
		AssertPropCount("syncs.data", 25).
		AssertProp("syncs.last_page", 2)

	client.Get("/syncs?page=2").
		AssertOK().
		AssertPropCount("syncs.data", 1)
}

func TestMissingSyncHistoryIsNotFound(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Get("/syncs/999").AssertNotFound()
}

func TestSyncHistoryFillsMissingDetailLists(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	sync := client.Create(factories.NotificationSync, func(row *models.NotificationSync) {
		row.Details = db.NewJSON(models.NotificationSyncDetails{})
	})

	client.Get("/syncs").
		AssertProp("syncs.data.0.imported", 0).
		AssertProp("syncs.data.0.updated", 0).
		AssertProp("syncs.data.0.removed", 0)

	client.Get(client.Route("syncs.show", &sync)).
		AssertOK().
		AssertPropCount("sync.details.imported", 0).
		AssertPropCount("sync.details.updated", 0).
		AssertPropCount("sync.details.removed", 0).
		AssertPropCount("sync.details.dismissed", 0).
		AssertPropCount("sync.details.markedDone", 0)
}

func TestPruningSyncHistoryDoesNothingWhenNothingIsOld(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	kept := client.Create(factories.NotificationSync)

	err := jobs.PruneNotificationSyncs(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.AssertModelExists(&kept)
}

func TestAMissingSubjectURLForcesAFullSweep(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: makeThreads(1, base)}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "legacy"
		n.SubjectType = models.SubjectIssue
		n.SubjectURL = nil
		n.TriagedAt = nil
		n.GitHubUpdatedAt = base
	})

	syncNow(t, client, false)

	sync := latestSync(t, client)
	if !sync.Full {
		t.Fatal("missing subject url did not record a full sweep")
	}

	exists, err := model.Query[models.Notification]().WhereEq("id", "legacy").Exists(client.Context())
	if err != nil || exists {
		t.Fatalf("legacy row survived the sweep, exists=%v err=%v", exists, err)
	}
}

func TestWorkflowOptions(t *testing.T) {
	t.Parallel()

	opts := workflows.SyncNotifications{}.WorkflowOptions()
	if opts.Queue != "workflows" {
		t.Fatalf("Queue = %s, want workflows", opts.Queue)
	}
}

func TestNotificationsSyncRouteStartsWorkflow(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	started := workflowtest.New(client)

	client.From("/syncs").Post("/notifications/sync", nil).AssertRedirect("/syncs")

	started.AssertStarted(func(w workflows.SyncNotifications) bool {
		return w.Refresh
	})
}

func latestSync(t *testing.T, client *laraveltest.Client) models.NotificationSync {
	t.Helper()

	sync, err := model.Query[models.NotificationSync]().
		OrderByDesc("id").
		First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return sync
}
