package jobs

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/events"
	"app/models"
)

const (
	syncSkipWithin = 10 * time.Second
	fullSyncEvery  = 30 * time.Minute
	syncErrorLimit = 200
)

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
