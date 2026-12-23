package github_test

import (
	"errors"
	"net/http"
	"testing"

	"app/github"
)

func TestSubjectRequestsOnlyThePathFromTheStoredURL(t *testing.T) {
	t.Parallel()

	var gotPath string

	client := testClient(t, func(writer http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path

		writeJSON(t, writer, map[string]any{
			"state":    "open",
			jsonMerged: false,
			"draft":    true,
			"user": map[string]any{
				"id":          7,
				"login":       "octocat",
				jsonAvatarURL: "https://avatars.githubusercontent.com/u/7",
			},
		})
	})

	subject, err := client.Subject(t.Context(), "https://evil.example/repos/acme/app/pulls/4")
	if err != nil {
		t.Fatal(err)
	}

	if gotPath != "/repos/acme/app/pulls/4" {
		t.Errorf("path = %q, want the stored subject path", gotPath)
	}

	if subject.State != "open" || !subject.Draft || subject.Merged {
		t.Errorf("subject = %+v, want an open draft", subject)
	}

	if subject.Author == nil || subject.Author.Login != "octocat" || subject.Author.ID != 7 {
		t.Errorf("author = %+v, want octocat", subject.Author)
	}
}

func TestSubjectReadsACommitAuthorWhenUserIsMissing(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(t, writer, map[string]any{
			"author": map[string]any{
				"id":          8,
				"login":       "committer",
				jsonAvatarURL: "https://avatars.githubusercontent.com/u/8",
			},
		})
	})

	subject, err := client.Subject(t.Context(), "https://api.github.com/repos/acme/app/commits/abc")
	if err != nil {
		t.Fatal(err)
	}

	if subject.Author == nil || subject.Author.Login != "committer" {
		t.Errorf("author = %+v, want committer", subject.Author)
	}
}

func TestSubjectTreatsAMissingResourceAsUnavailable(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, `{"message":"Not Found"}`, http.StatusNotFound)
	})

	_, err := client.Subject(t.Context(), "https://api.github.com/repos/acme/app/issues/1")
	if !errors.Is(err, github.ErrSubjectUnavailable) {
		t.Fatalf("error = %v, want ErrSubjectUnavailable", err)
	}
}

func TestSubjectKeepsATemporaryFailureRetryable(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, `{"message":"bad gateway"}`, http.StatusBadGateway)
	})

	_, err := client.Subject(t.Context(), "https://api.github.com/repos/acme/app/issues/1")
	if err == nil || errors.Is(err, github.ErrSubjectUnavailable) {
		t.Fatalf("error = %v, want a retryable failure", err)
	}
}

func TestSubjectRejectsAURLWithoutAPath(t *testing.T) {
	t.Parallel()

	client := github.NewClient("tok")

	_, err := client.Subject(t.Context(), "https://api.github.com")
	if !errors.Is(err, github.ErrSubjectUnavailable) {
		t.Fatalf("error = %v, want ErrSubjectUnavailable", err)
	}
}

func TestSubjectTreatsMergedAtAsMerged(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(t, writer, map[string]any{
			"state":     "closed",
			jsonMerged:  false,
			"merged_at": "2026-12-22T10:00:00Z",
		})
	})

	subject, err := client.Subject(t.Context(), "https://api.github.com/repos/acme/app/pulls/1")
	if err != nil {
		t.Fatal(err)
	}

	if !subject.Merged {
		t.Fatal("merged_at should count as merged")
	}
}
