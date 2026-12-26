package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/ignoredauthors"
	"app/handlers/ignoredrepositories"
	"app/handlers/notifications"
	"app/handlers/notificationsyncs"
	"app/handlers/oidcauth"
	"app/handlers/pullrequestmerges"
	"app/handlers/settings"
)

// Web registers the inbox, sync history, merge, ignore, and settings routes.
func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", notifications.Index).Name("notifications.index")
	route.Get("/repositories/{owner}/{repo}", notifications.Index).Name("notifications.repository")
	route.Delete("/notifications", notifications.Destroy).Name("notifications.destroy")
	route.Post("/notifications/sync", notificationsyncs.Store).Name("notifications.sync")
	route.Get("/syncs", notificationsyncs.Index).Name("syncs.index")
	route.Get("/syncs/{notification_sync}", notificationsyncs.Show).Name("syncs.show")

	route.Post("/pull-request-merges", pullrequestmerges.Store).Name("pull-request-merges.store")
	route.Post("/ignored-repositories", ignoredrepositories.Store).Name("ignored-repositories.store")

	route.Post("/ignored-authors", ignoredauthors.Store).Name("ignored-authors.store")
	route.Delete("/ignored-authors/{ignored_author}", ignoredauthors.Destroy).Name("ignored-authors.destroy")

	route.Get("/settings", settings.Edit).Name("settings.edit")
	route.Put("/settings", settings.Update).Name("settings.update")

	route.Get("/auth/oidc/redirect", oidcauth.Redirect).Name("oidc.redirect")
	route.Get("/auth/oidc/callback", oidcauth.Callback).Name("oidc.callback")
	route.Post("/auth/oidc/logout", oidcauth.Logout).Name("oidc.logout")
	route.Get("/auth/oidc/logged-out", oidcauth.LoggedOut).Name("oidc.logged-out")

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
