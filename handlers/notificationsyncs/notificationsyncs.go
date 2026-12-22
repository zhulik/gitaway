package notificationsyncs

import (
	"go.laravel.com/web"

	"app/actions"
)

func Store(r *web.Request) *web.Response {
	if err := actions.SyncNotifications(r, false); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("notifications.index")
}
