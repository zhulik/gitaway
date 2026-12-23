package ignoredauthors

import (
	"errors"

	laravel "go.laravel.com"
	"go.laravel.com/broadcast"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// NewIgnoredAuthor is the request body that ignores the author of one
// notification.
type NewIgnoredAuthor struct {
	NotificationID string `json:"notificationId"`
}

// Rules requires a notification ID.
func (f *NewIgnoredAuthor) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.NotificationID, rule.Required))
}

// Store ignores the author of the given notification.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewIgnoredAuthor]()
	if err != nil {
		return web.Fail(err)
	}

	err = actions.IgnoreAuthor(broadcast.ToOthers(r), form.NotificationID)

	switch {
	case err == nil:
	case errors.Is(err, actions.ErrOwnAuthor):
		inertia.Flash(r, "error", "You can't ignore yourself.")
	case errors.Is(err, actions.ErrUnknownAuthor):
		inertia.Flash(r, "error", "That notification is gone or has no known author.")
	default:
		laravel.Report(r, err)
		inertia.Flash(r, "error", "The author couldn't be ignored. Please try again.")
	}

	return web.Back()
}

// Destroy stops ignoring the given author.
func Destroy(r *web.Request) *web.Response {
	author, err := model.FromRoute[models.IgnoredAuthor](r)
	if err != nil {
		return web.Fail(err)
	}

	err = model.Delete(r, &author)
	if err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
