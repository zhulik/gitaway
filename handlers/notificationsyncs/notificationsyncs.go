package notificationsyncs

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/events"
	"app/jobs"
	"app/models"
)

const syncsPerPage = 25

type syncSummary struct {
	ID         int64      `json:"id"`
	Full       bool       `json:"full"`
	Status     string     `json:"status"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	DurationMs *int64     `json:"durationMs"`
	Error      *string    `json:"error"`
	Imported   int        `json:"imported"`
	Updated    int        `json:"updated"`
	Removed    int        `json:"removed"`
	Dismissed  int        `json:"dismissed"`
	MarkedDone int        `json:"markedDone"`
}

type syncDetail struct {
	syncSummary
	Details models.NotificationSyncDetails `json:"details"`
}

// Index renders the paginated sync history.
func Index(r *web.Request) *web.Response {
	head.Merge(r, head.Head{Title: "Syncs"})

	return inertia.Render("Syncs/Index", inertia.Props{
		"syncs": inertia.Lazy(func(ctx context.Context) (any, error) {
			page, err := model.Query[models.NotificationSync]().
				OrderByDesc("started_at").
				OrderByDesc("id").
				Paginate(r, r.Page(syncsPerPage))
			if err != nil {
				return nil, err
			}

			now := date.Now(ctx)
			return page.Map(func(sync models.NotificationSync) syncSummary {
				return summarizeSync(sync, now)
			}), nil
		}).Live(events.NotificationSyncsChanged{}),
	})
}

// Show renders one sync and the notification IDs it changed.
func Show(r *web.Request) *web.Response {
	sync, err := model.FromRoute[models.NotificationSync](r)
	if err != nil {
		return web.Fail(err)
	}

	head.Merge(r, head.Head{Title: "Sync"})

	return inertia.Render("Syncs/Show", inertia.Props{
		"sync": inertia.Lazy(func(ctx context.Context) (syncDetail, error) {
			fresh, err := model.Find[models.NotificationSync](ctx, sync.ID)
			if err != nil {
				return syncDetail{}, err
			}

			return syncDetail{
				syncSummary: summarizeSync(fresh, date.Now(ctx)),
				Details:     detailsOf(fresh),
			}, nil
		}).Live(events.NotificationSyncsChanged{}),
	})
}

// Store runs a refresh sync from GitHub and returns to the previous page.
func Store(r *web.Request) *web.Response {
	if err := queue.DispatchSync(r, jobs.SyncNotifications{Refresh: true}); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func summarizeSync(sync models.NotificationSync, now time.Time) syncSummary {
	details := detailsOf(sync)
	summary := syncSummary{
		ID:         sync.ID,
		Full:       sync.Full,
		Status:     sync.Status,
		StartedAt:  sync.StartedAt,
		FinishedAt: sync.FinishedAt,
		Error:      sync.Error,
		Imported:   len(details.Imported),
		Updated:    len(details.Updated),
		Removed:    len(details.Removed),
		Dismissed:  len(details.Dismissed),
		MarkedDone: len(details.MarkedDone),
	}

	end := now
	if sync.FinishedAt != nil {
		end = *sync.FinishedAt
	}
	ms := end.Sub(sync.StartedAt).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	summary.DurationMs = &ms

	return summary
}

func detailsOf(sync models.NotificationSync) models.NotificationSyncDetails {
	details := sync.Details.V
	empty := models.EmptySyncDetails()
	if details.Imported == nil {
		details.Imported = empty.Imported
	}
	if details.Updated == nil {
		details.Updated = empty.Updated
	}
	if details.Removed == nil {
		details.Removed = empty.Removed
	}
	if details.Dismissed == nil {
		details.Dismissed = empty.Dismissed
	}
	if details.MarkedDone == nil {
		details.MarkedDone = empty.MarkedDone
	}

	return details
}
