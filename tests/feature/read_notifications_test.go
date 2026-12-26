package feature_test

import (
	"testing"
	"time"

	"app/tests"
	"app/workflows"
	"go.laravel.com/workflowtest"
)

func readThreads() []fakeThread {
	return []fakeThread{
		{ID: "1", UpdatedAt: base, Read: true},
		{ID: "2", UpdatedAt: base, Read: true, Type: "Release", Reason: "subscribed"},
		{ID: "3", UpdatedAt: base},
		{ID: "4", UpdatedAt: base, Done: true},
		{ID: "5", UpdatedAt: base, Read: true, Revived: true},
	}
}

func TestReadNotificationsAreKeptByDefault(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: readThreads()}
	useGitHub(t, client, gh)

	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	if gh.called("DELETE") != 0 {
		t.Errorf("nothing should be marked done, got %v", gh.calls)
	}
}

func TestEnablingTheReadRuleMarksReadThreadsDone(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: readThreads()}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	client.PutJSON("/settings", map[string]any{"dismissReadNotifications": true}).AssertRedirect("/settings")

	if gh.called("DELETE /notifications/threads/1") != 1 ||
		gh.called("DELETE /notifications/threads/2") != 1 ||
		gh.called("DELETE") != 2 {
		t.Errorf("only threads 1 and 2 should be marked done, got %v", gh.calls)
	}

	assertVisible(t, client, "3")
	client.Get("/settings").
		AssertProp("settings.dismissReadNotifications", true).
		AssertProp("settings.dismissMergedPullRequests", false)
}

func TestSyncsMarkThreadsReadLaterDone(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{}
	useGitHub(t, client, gh)
	client.PutJSON("/settings", map[string]any{"dismissReadNotifications": true})

	gh.threads = []fakeThread{{ID: "1", UpdatedAt: base, Read: true}}

	client.Travel(30 * time.Minute)
	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	gh.threads = []fakeThread{{ID: "2", UpdatedAt: base, Read: true}}

	client.Travel(30 * time.Minute)
	workflowtest.Start(client, workflows.SyncNotifications{}).AssertCompleted()

	if gh.called("DELETE /notifications/threads/1") != 1 || gh.called("DELETE /notifications/threads/2") != 1 {
		t.Errorf("both threads should be marked done, got %v", gh.calls)
	}
}
