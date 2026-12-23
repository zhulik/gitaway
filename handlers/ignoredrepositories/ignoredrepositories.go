package ignoredrepositories

import (
	laravel "go.laravel.com"
	"go.laravel.com/broadcast"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// NewIgnoredRepositories is the request body that ignores the repositories of
// the given notifications.
type NewIgnoredRepositories struct {
	NotificationIDs []string `json:"notificationIds"`
}

// Rules requires between one and 5000 notification IDs.
func (f *NewIgnoredRepositories) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.NotificationIDs, rule.Required, rule.Max(models.MaxNotificationIDs), rule.Each(rule.Required)),
	)
}

// Store ignores the repositories of the given notifications on GitHub.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewIgnoredRepositories]()
	if err != nil {
		return web.Fail(err)
	}

	err = actions.IgnoreRepositories(broadcast.ToOthers(r), form.NotificationIDs)
	if err != nil {
		laravel.Report(r, err)
		inertia.Flash(r, "error", "GitHub didn't accept every ignore. The repositories still listed here are not ignored.")
	}

	return web.Back()
}
