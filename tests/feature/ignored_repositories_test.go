package feature_test

import (
	"slices"
	"testing"

	"app/tests"
)

func repositoryThreads() []fakeThread {
	threads := makeThreads(4, base)
	threads[1].Repository = "acme/api"
	threads[3].Repository = "acme/docs"

	return threads
}

func TestIgnoringRepositoriesDismissesEverythingTheySent(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: repositoryThreads()}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	// Thread 3 shares its repository with thread 1 but isn't selected.
	client.PostJSON("/ignored-repositories", map[string]any{"notificationIds": []string{"1", "2"}}).AssertRedirect("/")

	assertVisible(t, client, "4")
	client.AssertDatabaseCount("notifications", 1)

	if !slices.Equal(gh.ignored, []string{"acme/api", "acme/app"}) {
		t.Errorf("GitHub ignores %v", gh.ignored)
	}

	if got := gh.called("DELETE /notifications/threads/"); got != 3 {
		t.Errorf("%d threads were marked done, want 3", got)
	}
}

func TestARepositoryGitHubDoesNotIgnoreKeepsItsNotifications(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: repositoryThreads(), failIgnoring: []string{"acme/api"}}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	response := client.PostJSON("/ignored-repositories", map[string]any{
		"notificationIds": []string{"1", "2"},
	}).AssertRedirect("/")

	assertVisible(t, client, "2", "4")

	if !slices.Equal(gh.ignored, []string{"acme/app"}) {
		t.Errorf("GitHub ignores %v", gh.ignored)
	}

	if response.Flash[string]("error") == "" {
		t.Error("the page shows no error")
	}
}
