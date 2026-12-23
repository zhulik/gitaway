package settings

import (
	"go.laravel.com/db"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
)

// UpdatedSettings is the request body that saves the cleanup rules.
type UpdatedSettings struct {
	DismissMergedPullRequests bool `json:"dismissMergedPullRequests"`
	DismissClosedPullRequests bool `json:"dismissClosedPullRequests"`
	DismissReadNotifications  bool `json:"dismissReadNotifications"`
}

// Edit renders the settings page and the ignored author list.
func Edit(r *web.Request) *web.Response {
	settings, err := models.CurrentSettings(r)
	if err != nil {
		return web.Fail(err)
	}

	authors, err := model.Query[models.IgnoredAuthor]().OrderBy("login").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	head.Merge(r, head.Head{Title: "Settings"})

	return inertia.Render("Settings/Edit", inertia.Props{
		"settings":       settings,
		"ignoredAuthors": authors,
	})
}

// Update saves the cleanup rules and queues cleanup when a rule is turned on.
func Update(r *web.Request) *web.Response {
	form, err := r.Bind[UpdatedSettings]()
	if err != nil {
		return web.Fail(err)
	}

	settings, err := models.CurrentSettings(r)
	if err != nil {
		return web.Fail(err)
	}

	previous := settings

	err = model.Update(r, &settings, db.Values{
		"dismiss_merged_pull_requests": form.DismissMergedPullRequests,
		"dismiss_closed_pull_requests": form.DismissClosedPullRequests,
		"dismiss_read_notifications":   form.DismissReadNotifications,
	})
	if err != nil {
		return web.Fail(err)
	}

	enabled := !previous.DismissMergedPullRequests && settings.DismissMergedPullRequests ||
		!previous.DismissClosedPullRequests && settings.DismissClosedPullRequests ||
		!previous.DismissReadNotifications && settings.DismissReadNotifications
	if enabled {
		err := jobs.DispatchCleanup(r)
		if err != nil {
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("settings.edit")
}
