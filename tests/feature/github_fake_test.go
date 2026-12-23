package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"app/github"
	"app/services"
)

const viewerID = 1

type fakeThread struct {
	UpdatedAt   time.Time
	State       string
	Title       string
	Repository  string
	Type        string
	Reason      string
	ID          string
	AuthorID    int64
	AuthorLogin string
	Merged      bool
	Draft       bool
	Read        bool
	Done        bool
	Revived     bool
}

func (thread fakeThread) subjectPath() string {
	kind := map[string]string{"PullRequest": "pulls", "Issue": "issues"}[orDefault(thread.Type, "Issue")]
	if kind == "" {
		return ""
	}

	return "/repos/" + orDefault(thread.Repository, "acme/app") + "/" + kind + "/" + thread.ID
}

// fakeGitHub counts requests to the notification list in requests, and records
// every other request in calls.
type fakeGitHub struct {
	failIgnoring        []string
	failMerges          []string
	ignored             []string
	calls               []string
	missingSubjects     []string
	mergeMethods        []string
	mergeWithoutMerging []string
	alreadyMerged       []string
	threads             []fakeThread
	requests            atomic.Int64
	failPage            int
	mu                  sync.Mutex
	rateLimitDone       bool
	rateLimitIgnore     bool
	failDone            bool
	failSubjects        bool
	failViewer          bool
	omitLastLink        bool
}

func useGitHub(t *testing.T, client *laraveltest.Client, gh *fakeGitHub) {
	t.Helper()

	srv := httptest.NewServer(gh)
	t.Cleanup(srv.Close)

	services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL), github.WithWritePause(0))
}

func (f *fakeGitHub) ServeHTTP(writer http.ResponseWriter, r *http.Request) {
	writer.Header().Set("Content-Type", "application/json")

	if r.URL.Path == "/notifications" {
		f.list(writer, r)

		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, r.Method+" "+r.URL.Path)

	switch {
	case r.URL.Path == "/user":
		if f.failViewer {
			http.Error(writer, "{}", http.StatusBadGateway)

			return
		}

		reply(writer, map[string]any{"id": viewerID, "login": "me"})
	case strings.HasPrefix(r.URL.Path, "/notifications/threads/"):
		id := strings.TrimPrefix(r.URL.Path, "/notifications/threads/")
		if r.Method == http.MethodGet {
			f.thread(writer, id)

			return
		}

		f.done(writer, id)
	case strings.HasSuffix(r.URL.Path, "/merge"):
		f.merge(writer, r)
	case strings.HasSuffix(r.URL.Path, "/subscription"):
		f.ignore(writer, r, strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/repos/"), "/subscription"))
	default:
		f.subject(writer, r.URL.Path)
	}
}

func (f *fakeGitHub) called(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	count := 0

	for _, call := range f.calls {
		if strings.HasPrefix(call, prefix) {
			count++
		}
	}

	return count
}

func (f *fakeGitHub) thread(writer http.ResponseWriter, id string) {
	for _, thread := range f.threads {
		if thread.ID == id {
			reply(writer, map[string]any{"id": id, "unread": thread.Revived || !thread.Read && !thread.Done})

			return
		}
	}

	http.Error(writer, "{}", http.StatusNotFound)
}

func (f *fakeGitHub) done(writer http.ResponseWriter, id string) {
	if f.rateLimitDone {
		writer.Header().Set("X-Ratelimit-Remaining", "0")
		http.Error(writer, `{"message":"rate limited"}`, http.StatusForbidden)

		return
	}

	if f.failDone {
		http.Error(writer, "{}", http.StatusInternalServerError)

		return
	}

	before := len(f.threads)

	f.threads = slices.DeleteFunc(f.threads, func(thread fakeThread) bool { return thread.ID == id })

	if len(f.threads) == before {
		http.Error(writer, "{}", http.StatusNotFound)

		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

func (f *fakeGitHub) ignore(writer http.ResponseWriter, r *http.Request, repository string) {
	var body struct {
		Ignored bool `json:"ignored"`
	}

	_ = json.NewDecoder(r.Body).Decode(&body)

	if f.rateLimitIgnore {
		writer.Header().Set("X-Ratelimit-Remaining", "0")
		http.Error(writer, `{"message":"rate limited"}`, http.StatusForbidden)

		return
	}

	if r.Method != http.MethodPut || !body.Ignored || slices.Contains(f.failIgnoring, repository) {
		http.Error(writer, "{}", http.StatusInternalServerError)

		return
	}

	f.ignored = append(f.ignored, repository)

	reply(writer, body)
}

func (f *fakeGitHub) subject(writer http.ResponseWriter, path string) {
	if f.failSubjects {
		http.Error(writer, "{}", http.StatusBadGateway)

		return
	}

	for _, thread := range f.threads {
		if thread.subjectPath() != path || slices.Contains(f.missingSubjects, thread.ID) {
			continue
		}

		author := thread.AuthorID
		if author == 0 {
			author = 100
		}

		login := thread.AuthorLogin
		if login == "" {
			login = fmt.Sprintf("user-%d", author)
		}

		reply(writer, map[string]any{
			"state":  orDefault(thread.State, "open"),
			"merged": thread.Merged,
			"draft":  thread.Draft,
			"user": map[string]any{
				"id":         author,
				"login":      login,
				"avatar_url": fmt.Sprintf("https://avatars.githubusercontent.com/u/%d", author),
			},
		})

		return
	}

	http.Error(writer, "{}", http.StatusNotFound)
}

func (f *fakeGitHub) merge(writer http.ResponseWriter, r *http.Request) {
	var body struct {
		Method string `json:"merge_method"`
	}

	_ = json.NewDecoder(r.Body).Decode(&body)

	if r.Method != http.MethodPut {
		http.Error(writer, "{}", http.StatusMethodNotAllowed)

		return
	}

	f.mergeMethods = append(f.mergeMethods, body.Method)
	for index, thread := range f.threads {
		if thread.subjectPath()+"/merge" != r.URL.Path {
			continue
		}

		if slices.Contains(f.failMerges, thread.ID) {
			http.Error(writer, `{"message":"Pull request is not mergeable"}`, http.StatusMethodNotAllowed)

			return
		}

		if slices.Contains(f.mergeWithoutMerging, thread.ID) {
			reply(writer, map[string]any{"merged": false, "message": "Pull Request successfully merged"})

			return
		}

		if slices.Contains(f.alreadyMerged, thread.ID) || thread.Merged {
			f.threads[index].Merged = true
			f.threads[index].State = "closed"

			http.Error(writer, `{"message":"Pull request already merged"}`, http.StatusMethodNotAllowed)

			return
		}

		f.threads[index].Merged = true
		f.threads[index].State = "closed"

		reply(writer, map[string]any{"merged": true})

		return
	}

	http.Error(writer, "{}", http.StatusNotFound)
}

func (f *fakeGitHub) list(writer http.ResponseWriter, r *http.Request) {
	f.requests.Add(1)

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if perPage < 1 {
		perPage = 50
	}

	if f.failPage > 0 && page == f.failPage {
		http.Error(writer, "boom", http.StatusInternalServerError)

		return
	}

	f.mu.Lock()
	sorted := slices.Clone(f.threads)
	f.mu.Unlock()

	query := r.URL.Query()
	sorted = slices.DeleteFunc(sorted, func(thread fakeThread) bool {
		return (thread.Read || thread.Done) && query.Get("all") != "true" || thread.Done && query.Get("is_done") == "false"
	})
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].UpdatedAt.After(sorted[j].UpdatedAt)
	})

	total := len(sorted)
	lastPage := max(1, (total+perPage-1)/perPage)
	start := min((page-1)*perPage, total)
	pageItems := sorted[start:min(start+perPage, total)]

	var links []string
	if page < lastPage {
		links = append(links, fmt.Sprintf(
			`<http://%s/notifications?page=%d&per_page=%d>; rel="next"`,
			r.Host,
			page+1,
			perPage,
		))
		if !f.omitLastLink {
			links = append(links, fmt.Sprintf(
				`<http://%s/notifications?page=%d&per_page=%d>; rel="last"`,
				r.Host,
				lastPage,
				perPage,
			))
		}
	}

	if len(links) > 0 {
		writer.Header().Set("Link", strings.Join(links, ", "))
	}

	payload := make([]map[string]any, len(pageItems))

	for index, thread := range pageItems {
		subject := map[string]any{"title": thread.Title, "type": orDefault(thread.Type, "Issue"), "url": nil}
		if path := thread.subjectPath(); path != "" {
			subject["url"] = "https://api.github.com" + path
		}

		repository := orDefault(thread.Repository, "acme/app")

		payload[index] = map[string]any{
			"id":         thread.ID,
			"reason":     orDefault(thread.Reason, "mention"),
			"unread":     !thread.Read && !thread.Done,
			"updated_at": thread.UpdatedAt.UTC().Format(time.RFC3339),
			"subject":    subject,
			"repository": map[string]any{
				"full_name": repository,
				"html_url":  "https://github.com/" + repository,
				"private":   false,
				"owner":     map[string]any{"avatar_url": "https://avatars.githubusercontent.com/u/1"},
			},
		}
	}

	reply(writer, payload)
}

func makeThreads(n int, base time.Time) []fakeThread {
	out := make([]fakeThread, n)
	for i := range n {
		out[i] = fakeThread{
			ID:        strconv.Itoa(i + 1),
			Title:     fmt.Sprintf("Thread %d", i+1),
			UpdatedAt: base.Add(-time.Duration(i) * time.Minute),
		}
	}

	return out
}

func reply(writer http.ResponseWriter, body any) {
	err := json.NewEncoder(writer).Encode(body)
	if err != nil {
		panic(err)
	}
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}
