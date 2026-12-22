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
	ID        string
	Title     string
	UpdatedAt time.Time

	// These default to an open issue in acme/app by author 100 that mentions
	// the user.
	Repository string
	Type       string
	Reason     string
	AuthorID   int64
	State      string
	Merged     bool
	Draft      bool

	// Read and Done threads are only listed when a request asks for them.
	Read bool
	Done bool

	// Revived threads turn unread right after they were listed as read.
	Revived bool
}

func (th fakeThread) subjectPath() string {
	kind := map[string]string{"PullRequest": "pulls", "Issue": "issues"}[orDefault(th.Type, "Issue")]
	if kind == "" {
		return ""
	}

	return "/repos/" + orDefault(th.Repository, "acme/app") + "/" + kind + "/" + th.ID
}

// fakeGitHub counts requests to the notification list in requests, and records
// every other request in calls.
type fakeGitHub struct {
	threads      []fakeThread
	requests     atomic.Int64
	failPage     int
	omitLastLink bool

	missingSubjects     []string
	failSubjects        bool
	failDone            bool
	rateLimitDone       bool
	failIgnoring        []string
	failMerges          []string
	alreadyMerged       []string
	mergeWithoutMerging []string
	mergeMethods        []string

	mu      sync.Mutex
	calls   []string
	ignored []string
}

func useGitHub(t *testing.T, client *laraveltest.Client, gh *fakeGitHub) {
	t.Helper()

	srv := httptest.NewServer(gh)
	t.Cleanup(srv.Close)

	services.From(client.Context()).GitHub = github.NewClient("tok", github.WithBaseURL(srv.URL), github.WithWritePause(0))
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

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.URL.Path == "/notifications" {
		f.list(w, r)
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)

	switch {
	case r.URL.Path == "/user":
		reply(w, map[string]any{"id": viewerID, "login": "me"})
	case strings.HasPrefix(r.URL.Path, "/notifications/threads/"):
		id := strings.TrimPrefix(r.URL.Path, "/notifications/threads/")
		if r.Method == http.MethodGet {
			f.thread(w, id)
			return
		}
		f.done(w, id)
	case strings.HasSuffix(r.URL.Path, "/merge"):
		f.merge(w, r)
	case strings.HasSuffix(r.URL.Path, "/subscription"):
		f.ignore(w, r, strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/repos/"), "/subscription"))
	default:
		f.subject(w, r.URL.Path)
	}
}

func (f *fakeGitHub) thread(w http.ResponseWriter, id string) {
	for _, th := range f.threads {
		if th.ID == id {
			reply(w, map[string]any{"id": id, "unread": th.Revived || !th.Read && !th.Done})
			return
		}
	}

	http.Error(w, "{}", http.StatusNotFound)
}

func (f *fakeGitHub) done(w http.ResponseWriter, id string) {
	if f.rateLimitDone {
		w.Header().Set("X-RateLimit-Remaining", "0")
		http.Error(w, `{"message":"rate limited"}`, http.StatusForbidden)
		return
	}
	if f.failDone {
		http.Error(w, "{}", http.StatusInternalServerError)
		return
	}

	before := len(f.threads)
	f.threads = slices.DeleteFunc(f.threads, func(th fakeThread) bool { return th.ID == id })
	if len(f.threads) == before {
		http.Error(w, "{}", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeGitHub) ignore(w http.ResponseWriter, r *http.Request, repository string) {
	var body struct {
		Ignored bool `json:"ignored"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if r.Method != http.MethodPut || !body.Ignored || slices.Contains(f.failIgnoring, repository) {
		http.Error(w, "{}", http.StatusInternalServerError)
		return
	}

	f.ignored = append(f.ignored, repository)
	reply(w, body)
}

func (f *fakeGitHub) subject(w http.ResponseWriter, path string) {
	if f.failSubjects {
		http.Error(w, "{}", http.StatusBadGateway)
		return
	}

	for _, th := range f.threads {
		if th.subjectPath() != path || slices.Contains(f.missingSubjects, th.ID) {
			continue
		}

		author := th.AuthorID
		if author == 0 {
			author = 100
		}
		reply(w, map[string]any{
			"state":  orDefault(th.State, "open"),
			"merged": th.Merged,
			"draft":  th.Draft,
			"user": map[string]any{
				"id":         author,
				"login":      fmt.Sprintf("user-%d", author),
				"avatar_url": fmt.Sprintf("https://avatars.githubusercontent.com/u/%d", author),
			},
		})
		return
	}

	http.Error(w, "{}", http.StatusNotFound)
}

func (f *fakeGitHub) merge(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Method string `json:"merge_method"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if r.Method != http.MethodPut {
		http.Error(w, "{}", http.StatusMethodNotAllowed)
		return
	}
	f.mergeMethods = append(f.mergeMethods, body.Method)
	for i, th := range f.threads {
		if th.subjectPath()+"/merge" != r.URL.Path {
			continue
		}
		if slices.Contains(f.failMerges, th.ID) {
			http.Error(w, `{"message":"Pull request is not mergeable"}`, http.StatusMethodNotAllowed)
			return
		}
		if slices.Contains(f.mergeWithoutMerging, th.ID) {
			reply(w, map[string]any{"merged": false, "message": "Pull Request successfully merged"})
			return
		}
		if slices.Contains(f.alreadyMerged, th.ID) || th.Merged {
			f.threads[i].Merged = true
			f.threads[i].State = "closed"
			http.Error(w, `{"message":"Pull request already merged"}`, http.StatusMethodNotAllowed)
			return
		}
		f.threads[i].Merged = true
		f.threads[i].State = "closed"
		reply(w, map[string]any{"merged": true})
		return
	}
	http.Error(w, "{}", http.StatusNotFound)
}

func (f *fakeGitHub) list(w http.ResponseWriter, r *http.Request) {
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
		http.Error(w, "boom", http.StatusInternalServerError)
		return
	}

	f.mu.Lock()
	sorted := slices.Clone(f.threads)
	f.mu.Unlock()
	query := r.URL.Query()
	sorted = slices.DeleteFunc(sorted, func(th fakeThread) bool {
		return (th.Read || th.Done) && query.Get("all") != "true" || th.Done && query.Get("is_done") == "false"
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
		links = append(links, fmt.Sprintf(`<http://%s/notifications?page=%d&per_page=%d>; rel="next"`, r.Host, page+1, perPage))
		if !f.omitLastLink {
			links = append(links, fmt.Sprintf(`<http://%s/notifications?page=%d&per_page=%d>; rel="last"`, r.Host, lastPage, perPage))
		}
	}
	if len(links) > 0 {
		w.Header().Set("Link", strings.Join(links, ", "))
	}

	payload := make([]map[string]any, len(pageItems))
	for i, th := range pageItems {
		subject := map[string]any{"title": th.Title, "type": orDefault(th.Type, "Issue"), "url": nil}
		if path := th.subjectPath(); path != "" {
			subject["url"] = "https://api.github.com" + path
		}
		repository := orDefault(th.Repository, "acme/app")

		payload[i] = map[string]any{
			"id":         th.ID,
			"reason":     orDefault(th.Reason, "mention"),
			"unread":     !th.Read && !th.Done,
			"updated_at": th.UpdatedAt.UTC().Format(time.RFC3339),
			"subject":    subject,
			"repository": map[string]any{
				"full_name": repository,
				"html_url":  "https://github.com/" + repository,
				"private":   false,
				"owner":     map[string]any{"avatar_url": "https://avatars.githubusercontent.com/u/1"},
			},
		}
	}

	reply(w, payload)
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

func reply(w http.ResponseWriter, body any) {
	_ = json.NewEncoder(w).Encode(body)
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
