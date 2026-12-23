package pullrequestmerges

import (
	"errors"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/broadcast"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// NewPullRequestMerges is the request body that merges the pull requests named
// by the given notifications.
type NewPullRequestMerges struct {
	NotificationIDs []string `json:"notificationIds"`
}

// Rules requires between one and 5000 notification IDs.
func (f *NewPullRequestMerges) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.NotificationIDs, rule.Required, rule.Max(models.MaxNotificationIDs), rule.Each(rule.Required)),
	)
}

// Store merges the pull requests named by the given notifications. A refused
// merge flashes which pull request failed and leaves its rows in the list.
// Was implemented as part of PLAN-0001.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewPullRequestMerges]()
	if err != nil {
		return web.Fail(err)
	}

	err = actions.MergePullRequests(broadcast.ToOthers(r), form.NotificationIDs)
	if err != nil {
		if mergeErr, ok := errors.AsType[*actions.MergeError](err); ok {
			inertia.Flash(r, "error", fmt.Sprintf("%s (%s) could not be merged.", mergeErr.Title, mergeErr.Repository))
		} else {
			laravel.Report(r, err)
			inertia.Flash(r, "error", "The pull request could not be merged.")
		}
	}

	return web.Back()
}
