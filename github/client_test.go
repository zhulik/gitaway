package github_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/github"
)

func TestMissingTokenIsReportedOnTheFirstRequest(t *testing.T) {
	t.Parallel()

	for _, token := range []string{"", "  "} {
		client := github.NewClient(token)

		_, err := client.Viewer(t.Context())
		if !errors.Is(err, github.ErrTokenNotSet) {
			t.Errorf("Viewer(%q) error = %v, want ErrTokenNotSet", token, err)
		}

		_, _, err = client.NotificationsPage(t.Context(), 1)
		if !errors.Is(err, github.ErrTokenNotSet) {
			t.Errorf("NotificationsPage(%q) error = %v, want ErrTokenNotSet", token, err)
		}

		_, err = client.NotificationsHead(t.Context())
		if !errors.Is(err, github.ErrTokenNotSet) {
			t.Errorf("NotificationsHead(%q) error = %v, want ErrTokenNotSet", token, err)
		}

		_, err = client.Subject(t.Context(), "https://api.github.com/repos/acme/app/issues/1")
		if !errors.Is(err, github.ErrTokenNotSet) {
			t.Errorf("Subject(%q) error = %v, want ErrTokenNotSet", token, err)
		}

		err = client.MarkThreadDone(t.Context(), "1")
		if !errors.Is(err, github.ErrTokenNotSet) {
			t.Errorf("MarkThreadDone(%q) error = %v, want ErrTokenNotSet", token, err)
		}
	}
}

func TestNotificationsPageMapsHTMLURLs(t *testing.T) {
	t.Parallel()

	html := "https://github.com/acme/app"
	cases := []struct {
		id          string
		subjectType string
		apiURL      any
		want        string
	}{
		{"1", "PullRequest", "https://api.github.com/repos/acme/app/pulls/12", html + "/pull/12"},
		{"2", "Issue", "https://api.github.com/repos/acme/app/issues/7", html + "/issues/7"},
		{"3", "Commit", "https://api.github.com/repos/acme/app/commits/abc", html + "/commit/abc"},
		{"4", "Discussion", "https://api.github.com/repos/acme/app/discussions/3", html + "/discussions/3"},
		{"5", "Release", "https://api.github.com/repos/acme/app/releases/9", html + "/releases"},
		{"6", "CheckSuite", nil, html + "/actions"},
		{"7", "Discussion", nil, html + "/discussions"},
		{"8", "Release", nil, html + "/releases"},
		{"9", "RepositoryVulnerabilityAlert", nil, html + "/security/dependabot"},
		{"10", "RepositoryDependabotAlertsThread", nil, html + "/security/dependabot"},
		{"11", "Invitation", nil, html},
		{"12", "Issue", "https://example.com/repos/acme/app/issues/7", html},
	}

	payload := make([]map[string]any, len(cases))
	for i, test := range cases {
		payload[i] = notificationPayload(test.id, test.subjectType, test.apiURL)
	}

	client := testClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(t, writer, payload)
	})

	items, _, err := client.NotificationsPage(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != len(cases) {
		t.Fatalf("got %d notifications, want %d", len(items), len(cases))
	}

	for i, test := range cases {
		if items[i].HTMLURL != test.want {
			t.Errorf("%s html url = %q, want %q", test.subjectType, items[i].HTMLURL, test.want)
		}
	}
}

func TestNotificationsHeadReportsTheUnreadCount(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("per_page") != "1" {
			t.Errorf("per_page = %q, want 1", r.URL.Query().Get("per_page"))
		}

		writer.Header().Set("Link", `<http://`+r.Host+`/notifications?page=4&per_page=1>; rel="last"`)
		writeJSON(t, writer, []map[string]any{
			notificationPayload("9", "Issue", "https://api.github.com/repos/acme/app/issues/9"),
		})
	})

	head, err := client.NotificationsHead(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if head.Newest == nil || head.Newest.ID != "9" {
		t.Fatalf("newest = %+v, want thread 9", head.Newest)
	}

	if head.Newest.HTMLURL != "https://github.com/acme/app/issues/9" {
		t.Errorf("html url = %q", head.Newest.HTMLURL)
	}

	if !head.TotalKnown || head.Total != 4 {
		t.Errorf("total = %d known=%v, want 4", head.Total, head.TotalKnown)
	}
}

func TestNotificationsHeadTreatsAnEmptyInboxAsKnown(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(t, writer, []any{})
	})

	head, err := client.NotificationsHead(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if head.Newest != nil || !head.TotalKnown || head.Total != 0 {
		t.Fatalf("head = %+v, want an empty known inbox", head)
	}
}

func TestInboxPageAsksForReadThreadsThatAreNotDone(t *testing.T) {
	t.Parallel()

	client := testClient(t, func(writer http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("all") != "true" || r.URL.Query().Get("is_done") != "false" {
			t.Errorf("query = %s, want all=true and is_done=false", r.URL.RawQuery)
		}

		writeJSON(t, writer, []any{})
	})

	items, hasNext, err := client.InboxPage(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 0 || hasNext {
		t.Fatalf("items=%v hasNext=%v, want an empty last page", items, hasNext)
	}
}

func TestNotificationPagesStopsEarly(t *testing.T) {
	t.Parallel()

	var pages []string

	client := testClient(t, func(writer http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		pages = append(pages, page)

		if page == "1" {
			writer.Header().Set("Link", `<`+r.URL.Scheme+`://`+r.Host+`/notifications?page=2>; rel="next"`)
		}

		writeJSON(t, writer, []any{notificationPayload(page, "Issue", nil)})
	})

	var seen []string

	for items, err := range client.NotificationPages(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}

		seen = append(seen, items[0].ID)

		break
	}

	if len(pages) != 1 || len(seen) != 1 || seen[0] != "1" {
		t.Fatalf("pages=%v seen=%v, want only page 1", pages, seen)
	}
}

const (
	jsonMerged    = "merged"
	jsonAvatarURL = "avatar_url"
)

func notificationPayload(id, subjectType string, apiURL any) map[string]any {
	return map[string]any{
		"id":         id,
		"unread":     true,
		"updated_at": "2026-12-22T10:00:00Z",
		"reason":     "mention",
		"subject":    map[string]any{"title": "Thread " + id, "type": subjectType, "url": apiURL},
		"repository": map[string]any{
			"full_name": "acme/app",
			"html_url":  "https://github.com/acme/app",
			"owner":     map[string]any{jsonAvatarURL: "https://avatars.githubusercontent.com/u/1"},
		},
	}
}

func testClient(t *testing.T, handler http.HandlerFunc) *github.Client {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	return github.NewClient("tok", github.WithBaseURL(srv.URL), github.WithWritePause(0))
}

func writeJSON(t *testing.T, writer http.ResponseWriter, body any) {
	t.Helper()

	writer.Header().Set("Content-Type", "application/json")

	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}

	_, err = writer.Write(payload)
	if err != nil {
		t.Fatal(err)
	}
}
