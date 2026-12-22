package jobs

import (
	"context"
	"log/slog"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/events"
	"app/github"
	"app/models"
	"app/services"
)

const notificationsSyncLock = "notifications:sync"

// syncedColumns are the ones GitHub's list owns. Triage and dismissals own the
// others, so an upsert must not reset them.
var syncedColumns = []string{
	"reason", "unread", "subject_title", "subject_type", "subject_url", "html_url",
	"repository", "repository_url", "owner_avatar_url", "private", "github_updated_at",
}

type SyncNotifications struct {
	Full bool
}

func (SyncNotifications) JobOptions() queue.Options {
	return queue.Options{
		Tries:     3,
		Backoff:   []time.Duration{10 * time.Second, time.Minute},
		Timeout:   3 * time.Minute,
		UniqueFor: 10 * time.Minute,
	}
}

func (j SyncNotifications) UniqueID() string {
	if j.Full {
		return "full"
	}

	return "incremental"
}

func (j SyncNotifications) Handle(ctx context.Context) error {
	if err := j.sync(ctx); err != nil {
		return err
	}
	if !j.Full {
		return nil
	}

	return DispatchCleanup(ctx)
}

func (j SyncNotifications) sync(ctx context.Context) error {
	return cache.Lock(notificationsSyncLock, 3*time.Minute).BlockRun(ctx, 2*time.Minute, func(ctx context.Context) error {
		s := &syncer{gh: services.From(ctx).GitHub}
		syncErr := s.run(ctx, j.Full)

		// A failed run may already have changed or dismissed rows...
		if err := s.announce(ctx); err != nil {
			return err
		}

		return syncErr
	})
}

type syncer struct {
	gh        *github.Client
	changed   bool
	dismissed bool
}

func (s *syncer) run(ctx context.Context, full bool) error {
	if err := s.fetch(ctx, full); err != nil {
		return err
	}

	if _, err := actions.Viewer(ctx); err != nil {
		slog.WarnContext(ctx, "Looking up the GitHub user failed", "error", err)
	}

	return s.triage(ctx)
}

func (s *syncer) announce(ctx context.Context) error {
	if s.dismissed {
		if err := event.Dispatch(ctx, events.GitHubWritesPending{}); err != nil {
			return err
		}
	}
	if s.changed {
		return event.Dispatch(ctx, events.NotificationsChanged{})
	}

	return nil
}

func (s *syncer) fetch(ctx context.Context, full bool) error {
	if !full {
		var err error
		if full, err = missesSubjectURLs(ctx); err != nil {
			return err
		}
	}
	if full {
		return s.sweep(ctx)
	}

	total, totalKnown, newest, err := s.gh.NotificationsHead(ctx)
	if err != nil {
		return err
	}

	if newest == nil {
		return s.remove(ctx, model.Query[models.Notification]())
	}

	matches, err := s.headMatches(ctx, *newest)
	if err != nil {
		return err
	}

	if !matches {
		reachedEnd, err := s.catchUp(ctx)
		if err != nil || reachedEnd {
			return err
		}
	}

	if !totalKnown {
		return s.sweep(ctx)
	}

	localCount, err := model.Query[models.Notification]().Count(ctx)
	if err != nil {
		return err
	}
	if localCount != total {
		return s.sweep(ctx)
	}

	return nil
}

// missesSubjectURLs reports whether rows from before subject_url existed still
// need one, which only a sweep fills in because their threads did not change.
func missesSubjectURLs(ctx context.Context) (bool, error) {
	return model.Query[models.Notification]().
		WhereNull("triaged_at").
		WhereNull("subject_url").
		WhereIn("subject_type", []string{
			models.SubjectPullRequest, models.SubjectIssue, models.SubjectCommit, models.SubjectRelease,
		}).
		Exists(ctx)
}

func (s *syncer) headMatches(ctx context.Context, newest github.Notification) (bool, error) {
	stored, err := model.Query[models.Notification]().WhereEq("id", newest.ID).Get(ctx)
	if err != nil {
		return false, err
	}
	if len(stored) == 0 || !stored[0].GitHubUpdatedAt.Equal(newest.UpdatedAt) {
		return false, nil
	}

	newerCount, err := model.Query[models.Notification]().
		WhereGt("github_updated_at", newest.UpdatedAt).
		Count(ctx)
	if err != nil {
		return false, err
	}

	return newerCount == 0, nil
}

func (s *syncer) catchUp(ctx context.Context) (bool, error) {
	var seen []string
	var cutoff time.Time
	reachedEnd := false

	for page := 1; ; page++ {
		items, hasNext, err := s.gh.NotificationsPage(ctx, page)
		if err != nil {
			return false, err
		}
		if len(items) == 0 {
			reachedEnd = true
			break
		}

		hitKnown, err := s.store(ctx, items)
		if err != nil {
			return false, err
		}

		for _, item := range items {
			seen = append(seen, item.ID)
			if cutoff.IsZero() || item.UpdatedAt.Before(cutoff) {
				cutoff = item.UpdatedAt
			}
		}

		if hitKnown {
			break
		}
		if !hasNext {
			reachedEnd = true
			break
		}
	}

	if reachedEnd {
		return true, s.remove(ctx, model.Query[models.Notification]().WhereNotIn("id", seen))
	}

	return false, s.remove(ctx, model.Query[models.Notification]().
		WhereGt("github_updated_at", cutoff).
		WhereNotIn("id", seen))
}

func (s *syncer) sweep(ctx context.Context) error {
	var seen []string

	for page := 1; ; page++ {
		items, hasNext, err := s.gh.NotificationsPage(ctx, page)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			break
		}

		if _, err := s.store(ctx, items); err != nil {
			return err
		}

		for _, item := range items {
			seen = append(seen, item.ID)
		}

		if !hasNext {
			break
		}
	}

	return s.remove(ctx, model.Query[models.Notification]().WhereNotIn("id", seen))
}

func (s *syncer) remove(ctx context.Context, query *model.Builder[models.Notification]) error {
	removed, err := query.Delete(ctx)
	s.changed = s.changed || removed > 0

	return err
}

// store saves a page and reports whether it held a thread we already knew in
// its current state. New activity on a dismissed thread un-dismisses it.
func (s *syncer) store(ctx context.Context, items []github.Notification) (hitKnown bool, err error) {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}

	stored, err := model.Query[models.Notification]().WhereIn("id", ids).Get(ctx)
	if err != nil {
		return false, err
	}
	storedAt := make(map[string]time.Time, len(stored))
	for _, row := range stored {
		storedAt[row.ID] = row.GitHubUpdatedAt
	}

	var active []string
	for _, item := range items {
		updatedAt, known := storedAt[item.ID]
		switch {
		case !known:
			s.changed = true
		case updatedAt.Equal(item.UpdatedAt):
			hitKnown = true
		default:
			s.changed = true
			active = append(active, item.ID)
		}
	}

	if _, err := model.Upsert(ctx, toNotificationModels(items), []string{"id"}, syncedColumns...); err != nil {
		return false, err
	}

	// Clearing triaged_at keeps the row hidden until the rules ran again...
	_, err = model.Query[models.Notification]().
		Scope(models.Dismissed).
		WhereIn("id", active).
		Update(ctx, db.Values{"dismissed_at": nil, "done_attempts": 0, "triaged_at": nil})

	return hitKnown, err
}

func toNotificationModels(items []github.Notification) []models.Notification {
	out := make([]models.Notification, len(items))
	for i, item := range items {
		var subjectURL *string
		if item.SubjectURL != "" {
			subjectURL = &item.SubjectURL
		}

		out[i] = models.Notification{
			ID:              item.ID,
			Reason:          item.Reason,
			Unread:          item.Unread,
			SubjectTitle:    item.SubjectTitle,
			SubjectType:     item.SubjectType,
			SubjectURL:      subjectURL,
			HTMLURL:         item.HTMLURL,
			Repository:      item.Repository,
			RepositoryURL:   item.RepositoryURL,
			OwnerAvatarURL:  item.OwnerAvatarURL,
			Private:         item.Private,
			GitHubUpdatedAt: item.UpdatedAt,
		}
	}
	return out
}
