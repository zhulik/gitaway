package notifications

import (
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

type DismissedNotifications struct {
	IDs []string `json:"ids"`
}

func (f *DismissedNotifications) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.IDs, rule.Required, rule.Max(5000), rule.Each(rule.Required)),
	)
}

func Index(r *web.Request) *web.Response {
	viewerID, err := actions.CachedViewerID(r)
	if err != nil {
		return web.Fail(err)
	}

	visible := model.Query[models.Notification]().
		Scope(models.Visible).
		OrderByDesc("github_updated_at").
		OrderByDesc("id")
	pending := model.Query[models.Notification]().
		Scope(models.NotDismissed).
		Scope(models.NotTriaged)

	head.Merge(r, head.Head{Title: "Notifications"})

	return inertia.Render("Notifications/Index", inertia.Props{
		"notifications": inertia.Lazy(visible.Get).Live(events.NotificationsChanged{}),
		"pendingCount":  inertia.Lazy(pending.Count).Live(events.NotificationsChanged{}),
		"viewerId":      viewerID,
	})
}

func Destroy(r *web.Request) *web.Response {
	form, err := r.Validate[DismissedNotifications]()
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.DismissNotifications(broadcast.ToOthers(r), form.IDs); err != nil {
		laravel.Report(r, err)
		inertia.Flash(r, "error", "The notifications couldn't be marked as done. Please try again.")
	}

	return web.Back()
}
