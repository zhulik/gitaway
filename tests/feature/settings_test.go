package feature_test

import (
	"testing"

	"go.laravel.com/model"

	"app/models"
	"app/tests"
)

func TestSettingsPageShowsTheDefaultRulesAndIgnoredAuthors(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	author := models.IgnoredAuthor{GitHubID: 7, Login: "dependabot[bot]"}

	err := model.Create(client.Context(), &author)
	if err != nil {
		t.Fatal(err)
	}

	client.Get("/settings").
		AssertOK().
		AssertInertia("Settings/Edit").
		AssertProp("settings.dismissMergedPullRequests", false).
		AssertProp("settings.dismissClosedPullRequests", false).
		AssertProp("settings.dismissReadNotifications", false).
		AssertPropCount("ignoredAuthors", 1).
		AssertProp("ignoredAuthors.0.login", "dependabot[bot]")
}

func TestTurningACleanupRuleOffSavesTheSetting(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: mergedThreads()}
	useGitHub(t, client, gh)
	client.PutJSON("/settings", map[string]any{"dismissMergedPullRequests": true}).AssertRedirect("/settings")

	client.PutJSON("/settings", map[string]any{
		"dismissMergedPullRequests": false,
		"dismissClosedPullRequests": false,
		"dismissReadNotifications":  false,
	}).AssertRedirect("/settings")

	client.Get("/settings").AssertProp("settings.dismissMergedPullRequests", false)

	gh.threads = []fakeThread{{
		ID:        "8",
		UpdatedAt: base,
		Type:      "PullRequest",
		Reason:    "subscribed",
		Merged:    true,
	}}

	syncNow(t, client, false)
	assertVisible(t, client, "8")
}

func TestSavingSettingsWithoutEnablingARuleDoesNotCleanUp(t *testing.T) {
	t.Parallel()

	client := tests.New(t)
	gh := &fakeGitHub{threads: readThreads()}
	useGitHub(t, client, gh)
	syncNow(t, client, false)

	client.PutJSON("/settings", map[string]any{"dismissReadNotifications": true}).AssertRedirect("/settings")

	if gh.called("DELETE") != 2 {
		t.Fatalf("enabling the read rule marked %d threads done, want 2", gh.called("DELETE"))
	}

	gh.threads = append(gh.threads, fakeThread{ID: "9", UpdatedAt: base, Read: true})

	client.PutJSON("/settings", map[string]any{"dismissReadNotifications": true}).AssertRedirect("/settings")

	if gh.called("DELETE /notifications/threads/9") != 0 {
		t.Error("saving an already enabled rule cleaned up again")
	}
}
