package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/notifications"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", notifications.Index).Name("notifications.index")

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
