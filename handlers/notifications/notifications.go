package notifications

import (
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
)

func Index(r *web.Request) *web.Response {
	items, err := services.From(r).GitHub.Notifications(r)
	if err != nil {
		return web.Fail(err)
	}

	head.Merge(r, head.Head{Title: "Notifications"})

	return inertia.Render("Notifications/Index", inertia.Props{
		"notifications": items,
	})
}
