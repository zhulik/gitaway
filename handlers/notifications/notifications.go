package notifications

import (
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Index(r *web.Request) *web.Response {
	syncedAt, err := actions.SyncedAt(r)
	if err != nil {
		return web.Fail(err)
	}

	if syncedAt == nil {
		if err := actions.SyncNotifications(r, false); err != nil {
			return web.Fail(err)
		}

		syncedAt, err = actions.SyncedAt(r)
		if err != nil {
			return web.Fail(err)
		}
	}

	items, err := model.Query[models.Notification]().
		OrderByDesc("github_updated_at").
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	head.Merge(r, head.Head{Title: "Notifications"})

	return inertia.Render("Notifications/Index", inertia.Props{
		"notifications": items,
		"syncedAt":      syncedAt,
	})
}
