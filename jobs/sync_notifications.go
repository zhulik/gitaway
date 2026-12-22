package jobs

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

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
	syncSkipWithin        = 10 * time.Second
	fullSyncEvery         = 30 * time.Minute
	syncErrorLimit        = 200
)

// syncedColumns are the ones GitHub's list owns. Triage and dismissals own the
// others, so an upsert must not reset them.
var syncedColumns = []string{
	"reason", "unread", "subject_title", "subject_type", "subject_url", "html_url",
	"repository", "repository_url", "owner_avatar_url", "private", "github_updated_at",
}

type SyncNotifications struct {
	Refresh bool
}

func (SyncNotifications) JobOptions() queue.Options {
	return queue.Options{
		Tries:   1,
		Timeout: 50 * time.Second,
	}
}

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
		if failErr := finishSync(ctx, record, models.SyncFailed, shortError(err)); failErr != nil {
			return failErr
		}
	}

	return err
}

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
		if err := saveSync(ctx, record); err != nil {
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
		if err := s.cleanup(ctx); err != nil {
			syncErr = err
		}
	}

	if markErr := s.markDismissedDone(ctx); markErr != nil && syncErr == nil {
		syncErr = markErr
	}

	if err := s.announce(ctx); err != nil && syncErr == nil {
		syncErr = err
	}

	record.Details = db.NewJSON(s.details)
	if syncErr != nil {
		if err := finishSync(ctx, record, models.SyncFailed, shortError(syncErr)); err != nil {
			return err
		}
		return syncErr
	}

	if !record.Full && !s.details.Worked() && !s.triaged {
		return discardSync(ctx, record)
	}

	return finishSync(ctx, record, models.SyncSucceeded, "")
}

func (j SyncNotifications) shouldSweep(ctx context.Context) (full, scheduledFull bool, err error) {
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

func startSync(ctx context.Context, full bool) (*models.NotificationSync, error) {
	record := models.NotificationSync{
		Full:      full,
		Status:    models.SyncRunning,
		StartedAt: date.Now(ctx),
		Details:   db.NewJSON(models.EmptySyncDetails()),
	}
	if err := model.Create(ctx, &record); err != nil {
		return nil, err
	}
	if err := announceSyncs(ctx); err != nil {
		return nil, err
	}

	return &record, nil
}

func recentSyncFinished(ctx context.Context) (bool, error) {
	last, err := model.Query[models.NotificationSync]().
		WhereNotNull("finished_at").
		OrderByDesc("finished_at").
		OrderByDesc("id").
		First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return date.Now(ctx).Sub(*last.FinishedAt) < syncSkipWithin, nil
}

func lastFullSync(ctx context.Context) (models.NotificationSync, error) {
	return model.Query[models.NotificationSync]().
		WhereEq("full", true).
		WhereNotNull("finished_at").
		OrderByDesc("finished_at").
		OrderByDesc("id").
		First(ctx)
}

func saveSync(ctx context.Context, record *models.NotificationSync) error {
	ctx = context.WithoutCancel(ctx)
	if err := model.Save(ctx, record); err != nil {
		return err
	}

	return announceSyncs(ctx)
}

func finishSync(ctx context.Context, record *models.NotificationSync, status, message string) error {
	now := date.Now(ctx)
	record.Status = status
	record.FinishedAt = &now
	if message == "" {
		record.Error = nil
	} else {
		record.Error = &message
	}

	return saveSync(ctx, record)
}

func discardSync(ctx context.Context, record *models.NotificationSync) error {
	ctx = context.WithoutCancel(ctx)
	if err := model.Delete(ctx, record); err != nil {
		return err
	}

	return announceSyncs(ctx)
}

func announceSyncs(ctx context.Context) error {
	return event.Dispatch(ctx, events.NotificationSyncsChanged{})
}

func shortError(err error) string {
	if err == nil {
		return ""
	}
	if _, ok := errors.AsType[*cache.LockTimeoutError](err); ok {
		return "timed out waiting for the sync lock"
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "sync timed out"
	}

	msg := strings.TrimSpace(err.Error())
	if utf8.RuneCountInString(msg) <= syncErrorLimit {
		return msg
	}

	return string([]rune(msg)[:syncErrorLimit])
}

// PruneNotificationSyncs deletes history older than 7 days.
func PruneNotificationSyncs(ctx context.Context) error {
	deleted, err := model.Query[models.NotificationSync]().
		WhereLt("started_at", date.Now(ctx).Add(-7*24*time.Hour)).
		Delete(ctx)
	if err != nil || deleted == 0 {
		return err
	}

	return announceSyncs(ctx)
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
	if err := s.fetch(ctx, full); err != nil {
		_ = s.persistProgress(ctx)
		return err
	}
	if err := s.persistProgress(ctx); err != nil {
		return err
	}

	if _, err := actions.Viewer(ctx); err != nil {
		slog.WarnContext(ctx, "Looking up the GitHub user failed", "error", err)
	}

	if err := s.triage(ctx); err != nil {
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
			return err
		}
		if pending {
			if err := event.Dispatch(ctx, events.GitHubWritesPending{}); err != nil {
				return err
			}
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
	s.swept = true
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
	ids, err := query.Pluck[string](ctx, "id")
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}

	removed, err := model.Query[models.Notification]().WhereIn("id", ids).Delete(ctx)
	if err != nil {
		return err
	}
	if removed > 0 {
		s.changed = true
		s.details.Removed = append(s.details.Removed, ids...)
	}

	return nil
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
			s.details.Imported = append(s.details.Imported, item.ID)
		case updatedAt.Equal(item.UpdatedAt):
			hitKnown = true
		default:
			s.changed = true
			s.details.Updated = append(s.details.Updated, item.ID)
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

func (s *syncer) markDismissedDone(ctx context.Context) error {
	if len(s.details.Dismissed) == 0 {
		return nil
	}

	for _, id := range s.details.Dismissed {
		if err := ctx.Err(); err != nil {
			return err
		}

		notification, err := model.Query[models.Notification]().
			Scope(models.Dismissed).
			WhereEq("id", id).
			First(ctx)
		if db.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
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
		if _, err := pending.Delete(ctx); err != nil {
			return err
		}
		s.details.MarkedDone = append(s.details.MarkedDone, id)
		s.changed = true
	}

	return s.persistProgress(ctx)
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
