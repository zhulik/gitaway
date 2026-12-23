package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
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

const (
	notificationsSyncLock = "notifications:sync"
	syncLockLease         = 2 * time.Minute
	syncLockWait          = 50 * time.Second
	// syncTimeout is how long one notification sync may run.
	syncTimeout = 50 * time.Second
)

// SyncNotifications pulls GitHub notifications into the inbox. Refresh forces
// a full sweep even when a recent sync just finished.
type SyncNotifications struct {
	Refresh bool
}

// JobOptions runs the sync once and times it out at 50 seconds.
func (SyncNotifications) JobOptions() queue.Options {
	return queue.Options{
		Tries:   1,
		Timeout: syncTimeout,
	}
}

// Handle records the sync, waits for the sync lock, and pulls notifications
// from GitHub.
func (j SyncNotifications) Handle(ctx context.Context) error {
	record, err := startSync(ctx, j.Refresh)
	if err != nil {
		return err
	}

	err = cache.Lock(notificationsSyncLock, syncLockLease).BlockRun(ctx, syncLockWait, func(ctx context.Context) error {
		return j.runLocked(ctx, record)
	})
	if err == nil {
		return nil
	}

	if record.Status == models.SyncRunning {
		failErr := finishSync(ctx, record, models.SyncFailed, shortError(err))
		if failErr != nil {
			return failErr
		}
	}

	return fmt.Errorf("run notification sync: %w", err)
}

//nolint:cyclop,funlen // skip, sweep, cleanup, announce, and finish stay in one sequence
func (j SyncNotifications) runLocked(ctx context.Context, record *models.NotificationSync) error {
	if !j.Refresh {
		skip, err := recentSyncFinished(ctx)
		if err != nil {
			return err
		}

		if skip {
			return discardSync(ctx, record)
		}
	}

	full, scheduledFull, err := j.shouldSweep(ctx)
	if err != nil {
		return err
	}

	if full && !record.Full {
		record.Full = true

		err = saveSync(ctx, record)
		if err != nil {
			return err
		}
	}

	s := &syncer{
		gh:      services.From(ctx).GitHub,
		record:  record,
		details: record.Details.V,
	}

	syncErr := s.run(ctx, full)
	if syncErr == nil && s.swept && !record.Full {
		record.Full = true
	}

	if syncErr == nil && s.shouldCleanup(j.Refresh, scheduledFull) {
		err = s.cleanup(ctx)
		if err != nil {
			syncErr = err
		}
	}

	markErr := s.markDismissedDone(ctx)
	if markErr != nil && syncErr == nil {
		syncErr = markErr
	}

	err = s.announce(ctx)
	if err != nil && syncErr == nil {
		syncErr = err
	}

	record.Details = db.NewJSON(s.details)
	if syncErr != nil {
		err := finishSync(ctx, record, models.SyncFailed, shortError(syncErr))
		if err != nil {
			return err
		}

		return syncErr
	}

	if !record.Full && !s.details.Worked() && !s.triaged {
		return discardSync(ctx, record)
	}

	return finishSync(ctx, record, models.SyncSucceeded, "")
}

func (j SyncNotifications) shouldSweep(ctx context.Context) (bool, bool, error) {
	if j.Refresh {
		return true, false, nil
	}

	last, err := lastFullSync(ctx)
	if db.IsNotFound(err) {
		return true, true, nil
	}

	if err != nil {
		return false, false, err
	}

	at := last.StartedAt
	if last.FinishedAt != nil {
		at = *last.FinishedAt
	}

	if !date.Now(ctx).Before(at.Add(fullSyncEvery)) {
		return true, true, nil
	}

	return false, false, nil
}

type syncer struct {
	gh        *github.Client
	record    *models.NotificationSync
	details   models.NotificationSyncDetails
	changed   bool
	dismissed bool
	triaged   bool
	swept     bool
}

func (s *syncer) run(ctx context.Context, full bool) error {
	err := s.fetch(ctx, full)
	if err != nil {
		_ = s.persistProgress(ctx)

		return err
	}

	err = s.persistProgress(ctx)
	if err != nil {
		return err
	}

	_, err = actions.Viewer(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Looking up the GitHub user failed", "error", err)
	}

	err = s.triage(ctx)
	if err != nil {
		_ = s.persistProgress(ctx)

		return err
	}

	return s.persistProgress(ctx)
}

func (s *syncer) persistProgress(ctx context.Context) error {
	if s.record == nil {
		return nil
	}

	s.record.Details = db.NewJSON(s.details)
	s.record.Full = s.record.Full || s.swept

	return saveSync(ctx, s.record)
}

func (s *syncer) shouldCleanup(_, scheduledFull bool) bool {
	if scheduledFull {
		return true
	}

	return s.details.Worked() || s.triaged
}

func (s *syncer) announce(ctx context.Context) error {
	if s.dismissed {
		pending, err := model.Query[models.Notification]().Scope(models.Dismissed).Exists(ctx)
		if err != nil {
			return fmt.Errorf("check pending dismissals: %w", err)
		}

		if pending {
			err := event.Dispatch(ctx, events.GitHubWritesPending{})
			if err != nil {
				return fmt.Errorf("announce pending github writes: %w", err)
			}
		}
	}

	if s.changed {
		err := event.Dispatch(ctx, events.NotificationsChanged{})
		if err != nil {
			return fmt.Errorf("announce notification changes: %w", err)
		}
	}

	return nil
}

func (s *syncer) fetch(ctx context.Context, full bool) error {
	if !full {
		var err error

		full, err = missesSubjectURLs(ctx)
		if err != nil {
			return err
		}

		if !full {
			full, err = missesDraft(ctx)
			if err != nil {
				return err
			}
		}
	}

	if full {
		return s.sweep(ctx)
	}

	total, totalKnown, newest, err := s.gh.NotificationsHead(ctx)
	if err != nil {
		return fmt.Errorf("fetch github notification head: %w", err)
	}

	if newest == nil {
		return s.remove(ctx, model.Query[models.Notification]())
	}

	matches, err := s.headMatches(ctx, *newest)
	if err != nil {
		return err
	}

	if !matches {
		reachedEnd, catchUpErr := s.catchUp(ctx)
		if catchUpErr != nil {
			return catchUpErr
		}

		if reachedEnd {
			return nil
		}
	}

	if !totalKnown {
		return s.sweep(ctx)
	}

	localCount, err := model.Query[models.Notification]().Count(ctx)
	if err != nil {
		return fmt.Errorf("count stored notifications: %w", err)
	}

	if localCount != total {
		return s.sweep(ctx)
	}

	return nil
}

// missesSubjectURLs reports whether rows from before subject_url existed still
// need one, which only a sweep fills in because their threads did not change.
func missesSubjectURLs(ctx context.Context) (bool, error) {
	missing, err := model.Query[models.Notification]().
		Scope(models.NotTriaged).
		Scope(models.MissingSubjectURL).
		WhereIn("subject_type", []string{
			models.SubjectPullRequest, models.SubjectIssue, models.SubjectCommit, models.SubjectRelease,
		}).
		Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("check missing subject urls: %w", err)
	}

	return missing, nil
}

func (s *syncer) headMatches(ctx context.Context, newest github.Notification) (bool, error) {
	stored, err := model.Query[models.Notification]().WhereEq("id", newest.ID).Get(ctx)
	if err != nil {
		return false, fmt.Errorf("load newest stored notification: %w", err)
	}

	if len(stored) == 0 || !stored[0].GitHubUpdatedAt.Equal(newest.UpdatedAt) {
		return false, nil
	}

	newerCount, err := model.Query[models.Notification]().
		WhereGt("github_updated_at", newest.UpdatedAt).
		Count(ctx)
	if err != nil {
		return false, fmt.Errorf("count newer stored notifications: %w", err)
	}

	return newerCount == 0, nil
}

func (s *syncer) catchUp(ctx context.Context) (bool, error) {
	var (
		seen   []string
		cutoff time.Time
	)

	reachedEnd := false

	for page := 1; ; page++ {
		items, hasNext, err := s.gh.NotificationsPage(ctx, page)
		if err != nil {
			return false, fmt.Errorf("fetch github notifications page %d: %w", page, err)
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
		err := s.remove(ctx, model.Query[models.Notification]().WhereNotIn("id", seen))
		if err != nil {
			return true, err
		}

		return true, nil
	}

	err := s.remove(ctx, model.Query[models.Notification]().
		WhereGt("github_updated_at", cutoff).
		WhereNotIn("id", seen))
	if err != nil {
		return false, err
	}

	return false, nil
}

func (s *syncer) sweep(ctx context.Context) error {
	s.swept = true

	var seen []string

	for page := 1; ; page++ {
		items, hasNext, err := s.gh.NotificationsPage(ctx, page)
		if err != nil {
			return fmt.Errorf("fetch github notifications page %d: %w", page, err)
		}

		if len(items) == 0 {
			break
		}

		_, err = s.store(ctx, items)
		if err != nil {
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
	ids, err := query.Pluck[string](ctx, "id")
	if err != nil {
		return fmt.Errorf("list notifications to remove: %w", err)
	}

	if len(ids) == 0 {
		return nil
	}

	removed, err := model.Query[models.Notification]().WhereIn("id", ids).Delete(ctx)
	if err != nil {
		return fmt.Errorf("remove notifications: %w", err)
	}

	if removed > 0 {
		s.changed = true
		s.details.Removed = append(s.details.Removed, ids...)
	}

	return nil
}

// store saves a page and reports whether it held a thread we already knew in
// its current state. New activity on a dismissed thread un-dismisses it.
func (s *syncer) store(ctx context.Context, items []github.Notification) (bool, error) {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}

	stored, err := model.Query[models.Notification]().WhereIn("id", ids).Get(ctx)
	if err != nil {
		return false, fmt.Errorf("load stored notifications: %w", err)
	}

	storedAt := make(map[string]time.Time, len(stored))
	for _, row := range stored {
		storedAt[row.ID] = row.GitHubUpdatedAt
	}

	hitKnown := false

	var active []string

	for _, item := range items {
		updatedAt, known := storedAt[item.ID]

		switch {
		case !known:
			s.changed = true
			s.details.Imported = append(s.details.Imported, item.ID)
		case updatedAt.Equal(item.UpdatedAt):
			hitKnown = true
		default:
			s.changed = true
			s.details.Updated = append(s.details.Updated, item.ID)
			active = append(active, item.ID)
		}
	}

	_, err = model.Upsert(ctx, toNotificationModels(items), []string{"id"}, syncedColumns...)
	if err != nil {
		return false, fmt.Errorf("upsert notifications: %w", err)
	}

	// Clearing triaged_at keeps the row hidden until the rules ran again...
	_, err = model.Query[models.Notification]().
		Scope(models.Dismissed).
		WhereIn("id", active).
		Update(ctx, db.Values{"dismissed_at": nil, "done_attempts": 0, "triaged_at": nil})
	if err != nil {
		return false, fmt.Errorf("revive dismissed notifications: %w", err)
	}

	return hitKnown, nil
}

func (s *syncer) markDismissedDone(ctx context.Context) error {
	if len(s.details.Dismissed) == 0 {
		return nil
	}

	for _, id := range s.details.Dismissed {
		err := ctx.Err()
		if err != nil {
			return fmt.Errorf("mark dismissed notifications done: %w", err)
		}

		notification, err := model.Query[models.Notification]().
			Scope(models.Dismissed).
			WhereEq("id", id).
			First(ctx)
		if db.IsNotFound(err) {
			continue
		}

		if err != nil {
			return fmt.Errorf("load dismissed notification %s: %w", id, err)
		}

		err = s.gh.MarkThreadDone(ctx, notification.ID)
		if github.IsRateLimited(err) {
			slog.WarnContext(ctx, "GitHub rate limit reached, remaining dismissals wait for the flush", "error", err)

			return nil
		}

		if err != nil {
			slog.WarnContext(ctx, "Marking a notification done failed", "id", notification.ID, "error", err)

			continue
		}

		pending := model.Query[models.Notification]().
			Scope(models.Dismissed).
			WhereEq("id", notification.ID).
			WhereEq("github_updated_at", notification.GitHubUpdatedAt)

		_, err = pending.Delete(ctx)
		if err != nil {
			return fmt.Errorf("delete dismissed notification %s: %w", notification.ID, err)
		}

		s.details.MarkedDone = append(s.details.MarkedDone, id)
		s.changed = true
	}

	return s.persistProgress(ctx)
}

// missesDraft reports whether pull requests from before draft was stored still
// need a lookup, which only a sweep fills in because their threads did not
// change. Was implemented as part of PLAN-0001.
func missesDraft(ctx context.Context) (bool, error) {
	missing, err := model.Query[models.Notification]().
		Scope(models.MissingPullRequestDraft).
		Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("check missing pull request drafts: %w", err)
	}

	return missing, nil
}
