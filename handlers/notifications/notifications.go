package notifications

import (
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/broadcast"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/events"
	"app/models"
)

const (
	defaultSort = "count"
	defaultDir  = "desc"
)

// DismissedNotifications is the request body that marks inbox rows as done.
type DismissedNotifications struct {
	IDs []string `json:"ids"`
}

// Rules requires between one and 5000 notification IDs.
func (f *DismissedNotifications) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.IDs, rule.Required, rule.Max(models.MaxNotificationIDs), rule.Each(rule.Required)),
	)
}

// InboxQuery is the sort and direction of the repository sidebar.
type InboxQuery struct {
	Sort string `json:"sort"`
	Dir  string `json:"dir"`
}

type repositorySummary struct {
	UpdatedAt      time.Time `json:"updatedAt"`
	Repository     string    `json:"repository"`
	OwnerAvatarURL string    `json:"ownerAvatarUrl"`
	Count          int       `json:"count"`
}

// Index renders the inbox, optionally filtered to one repository.
func Index(r *web.Request) *web.Response {
	viewerID, err := actions.CachedViewerID(r)
	if err != nil {
		return web.Fail(err)
	}

	query, err := r.Query[InboxQuery]()
	if err != nil {
		return web.Fail(err)
	}

	sort, dir := inboxSort(query)

	visible, err := model.Query[models.Notification]().
		Scope(models.Visible).
		OrderByDesc("github_updated_at").
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	if visible == nil {
		visible = []models.Notification{}
	}

	listed := visible

	var repository *string
	if selected := selectedRepository(r); selected != "" {
		repository = &selected
		listed = notificationsIn(visible, selected)
	}

	pending := model.Query[models.Notification]().
		Scope(models.NotDismissed).
		Scope(models.NotTriaged)

	head.Merge(r, head.Head{Title: "Notifications"})

	return inertia.Render("Notifications/Index", inertia.Props{
		"notifications": inertia.Live(listed, events.NotificationsChanged{}),
		"repositories":  inertia.Live(summarizeRepositories(visible, sort, dir), events.NotificationsChanged{}),
		"repository":    repository,
		"sort":          sort,
		"dir":           dir,
		"pendingCount":  inertia.Lazy(pending.Count).Live(events.NotificationsChanged{}),
		"viewerId":      viewerID,
	})
}

// Destroy marks the given notifications as done.
func Destroy(r *web.Request) *web.Response {
	form, err := r.Validate[DismissedNotifications]()
	if err != nil {
		return web.Fail(err)
	}

	err = actions.DismissNotifications(broadcast.ToOthers(r), form.IDs)
	if err != nil {
		laravel.Report(r, err)
		inertia.Flash(r, "error", "The notifications couldn't be marked as done. Please try again.")
	}

	return web.Back()
}

func inboxSort(query InboxQuery) (string, string) {
	sort := query.Sort
	switch sort {
	case "name", "updated", "count":
	default:
		sort = defaultSort
	}

	dir := query.Dir
	switch dir {
	case "asc", "desc":
	default:
		dir = defaultDir
	}

	return sort, dir
}

func selectedRepository(r *web.Request) string {
	owner := r.PathValue("owner")

	repo := r.PathValue("repo")

	if owner == "" || repo == "" {
		return ""
	}

	return owner + "/" + repo
}

func notificationsIn(notifications []models.Notification, repository string) []models.Notification {
	listed := make([]models.Notification, 0)

	for _, notification := range notifications {
		if notification.Repository == repository {
			listed = append(listed, notification)
		}
	}

	return listed
}

func summarizeRepositories(notifications []models.Notification, sort, dir string) []repositorySummary {
	index := map[string]int{}
	summaries := make([]repositorySummary, 0)

	for _, notification := range notifications {
		position, seen := index[notification.Repository]
		if !seen {
			index[notification.Repository] = len(summaries)
			summaries = append(summaries, repositorySummary{
				Repository:     notification.Repository,
				OwnerAvatarURL: notification.OwnerAvatarURL,
				Count:          1,
				UpdatedAt:      notification.GitHubUpdatedAt,
			})

			continue
		}

		summaries[position].Count++
		if notification.GitHubUpdatedAt.After(summaries[position].UpdatedAt) {
			summaries[position].UpdatedAt = notification.GitHubUpdatedAt
		}
	}

	slices.SortFunc(summaries, func(left, right repositorySummary) int {
		cmp := compareRepositories(left, right, sort)
		if dir == "desc" {
			cmp = -cmp
		}

		if cmp != 0 {
			return cmp
		}

		return strings.Compare(left.Repository, right.Repository)
	})

	return summaries
}

func compareRepositories(left, right repositorySummary, sort string) int {
	switch sort {
	case "name":
		return strings.Compare(left.Repository, right.Repository)
	case "updated":
		return left.UpdatedAt.Compare(right.UpdatedAt)
	default:
		return left.Count - right.Count
	}
}
