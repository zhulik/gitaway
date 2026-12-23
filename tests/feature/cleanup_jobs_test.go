package feature_test

import (
	"testing"

	"app/jobs"
	"app/tests"
)

func TestReadCleanupJobDoesNothingWhileTheRuleIsOff(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: readThreads()}
	useGitHub(t, client, gh)

	client.Attempt(jobs.DismissReadNotifications{}).AssertSucceeded()

	if gh.called("DELETE") != 0 {
		t.Errorf("read cleanup ran while the rule was off: %v", gh.calls)
	}
}

func TestFinishedPullRequestCleanupDoesNothingWhileBothRulesAreOff(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: mergedThreads()}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	client.Attempt(jobs.DismissFinishedPullRequests{Merged: true, Closed: true}).AssertSucceeded()

	assertVisible(t, client, "1", "2", "3", "4")

	if gh.called("DELETE") != 0 {
		t.Errorf("finished pull request cleanup ran while the rules were off: %v", gh.calls)
	}
}

func TestReadCleanupLeavesAThreadThatBecameUnread(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: []fakeThread{
		{ID: "1", UpdatedAt: base, Read: true, Revived: true},
	}}
	useGitHub(t, client, gh)

	client.PutJSON("/settings", map[string]any{"dismissReadNotifications": true}).AssertRedirect("/settings")

	if gh.called("DELETE") != 0 {
		t.Errorf("a revived unread thread was marked done: %v", gh.calls)
	}
}
