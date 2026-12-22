package notificationsyncs

import (
	"go.laravel.com/web"

	"app/jobs"
)

func Store(r *web.Request) *web.Response {
	if err := (jobs.SyncNotifications{}).Handle(r); err != nil {
		return web.Fail(err)
	}

	if err := jobs.DispatchCleanup(r); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("notifications.index")
}
