package github_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"app/github"
)

func TestMarkThreadDoneTreatsAMissingThreadAsDone(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/notifications/threads/1" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}

		http.Error(writer, `{"message":"Not Found"}`, http.StatusNotFound)
	})

	err := client.MarkThreadDone(t.Context(), "1")
	if err != nil {
		t.Fatal(err)
	}
}

func TestThreadUnreadReportsGitHubsFlag(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/notifications/threads/4" {
			t.Errorf("path = %q", r.URL.Path)
		}

		writeJSON(t, writer, map[string]any{"id": "4", "unread": true})
	})

	unread, err := client.ThreadUnread(t.Context(), "4")
	if err != nil {
		t.Fatal(err)
	}

	if !unread {
		t.Fatal("expected the thread to be unread")
	}
}

func TestIgnoreRepositoryPutsAnIgnoredSubscription(t *testing.T) {
	t.Parallel()

	var (
		gotPath string
		ignored bool
	)

	client := testClient(t, func(writer http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path

		var body struct {
			Ignored bool `json:"ignored"`
		}

		_ = json.NewDecoder(r.Body).Decode(&body)
		ignored = body.Ignored

		writeJSON(t, writer, body)
	})

	err := client.IgnoreRepository(t.Context(), "acme/app")
	if err != nil {
		t.Fatal(err)
	}

	if gotPath != "/repos/acme/app/subscription" {
		t.Errorf("path = %q, want the repository subscription", gotPath)
	}

	if !ignored {
		t.Fatal("expected ignored=true")
	}
}

func TestIgnoreRepositoryRejectsANameThatIsNotOwnerRepo(t *testing.T) {
	t.Parallel()

	client := github.NewClient("tok")

	for _, name := range []string{"acme", "/app", "acme/", ""} {
		err := client.IgnoreRepository(t.Context(), name)
		if !errors.Is(err, github.ErrNotRepositoryName) {
			t.Errorf("IgnoreRepository(%q) error = %v, want ErrNotRepositoryName", name, err)
		}
	}
}

func TestMarkThreadDoneReportsARateLimit(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("X-Ratelimit-Remaining", "0")
		http.Error(writer, `{"message":"rate limited"}`, http.StatusForbidden)
	})

	err := client.MarkThreadDone(t.Context(), "1")
	if !github.IsRateLimited(err) {
		t.Fatalf("error = %v, want a rate limit", err)
	}
}

func TestMarkThreadDoneReportsTooManyRequests(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, `{"message":"slow down"}`, http.StatusTooManyRequests)
	})

	err := client.MarkThreadDone(t.Context(), "1")
	if !github.IsRateLimited(err) {
		t.Fatalf("error = %v, want a rate limit", err)
	}
}
