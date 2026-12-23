package github_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"app/github"
)

func TestMergePullRequestSendsAMergeCommitToTheStoredPath(t *testing.T) {
	t.Parallel()

	var gotPath, gotMethod string

	client := testClient(t, func(writer http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path

		var body struct {
			Method string `json:"merge_method"`
		}

		_ = json.NewDecoder(r.Body).Decode(&body)
		gotMethod = body.Method

		writeJSON(t, writer, map[string]any{jsonMerged: true})
	})

	err := client.MergePullRequest(t.Context(), "https://evil.example/repos/acme/app/pulls/12")
	if err != nil {
		t.Fatal(err)
	}

	if gotPath != "/repos/acme/app/pulls/12/merge" {
		t.Errorf("path = %q, want the stored pull request merge path", gotPath)
	}

	if gotMethod != "merge" {
		t.Errorf("merge method = %q, want merge", gotMethod)
	}
}

func TestMergePullRequestReportsAlreadyMerged(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, `{"message":"Pull request already merged"}`, http.StatusMethodNotAllowed)
	})

	err := client.MergePullRequest(t.Context(), "https://api.github.com/repos/acme/app/pulls/12")
	if !errors.Is(err, github.ErrAlreadyMerged) {
		t.Fatalf("error = %v, want ErrAlreadyMerged", err)
	}
}

func TestMergePullRequestRejectsAResponseThatDidNotMerge(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(t, writer, map[string]any{jsonMerged: false, "message": "Pull Request successfully merged"})
	})

	err := client.MergePullRequest(t.Context(), "https://api.github.com/repos/acme/app/pulls/12")
	if !errors.Is(err, github.ErrNotMerged) {
		t.Fatalf("error = %v, want ErrNotMerged", err)
	}
}

func TestMergePullRequestRejectsAURLThatIsNotAPullRequest(t *testing.T) {
	t.Parallel()

	client := github.NewClient("tok")

	for _, subjectURL := range []string{
		"https://api.github.com/repos/acme/app/issues/12",
		"https://api.github.com/repos/acme/app/pulls/abc",
		"https://api.github.com/repos/acme/pulls/12",
		"://bad",
	} {
		err := client.MergePullRequest(t.Context(), subjectURL)
		if err == nil {
			t.Errorf("MergePullRequest(%q) succeeded, want an error", subjectURL)
		}
	}
}
