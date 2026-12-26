package jobs

import (
	"context"
	"errors"
	"fmt"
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

// StartSync creates a new notification sync record. Exported as part of PLAN-0006.
func StartSync(ctx context.Context, full bool) (*models.NotificationSync, error) {
	record := models.NotificationSync{
		Full:      full,
		Status:    models.SyncRunning,
		StartedAt: date.Now(ctx),
		Details:   db.NewJSON(models.EmptySyncDetails()),
	}

	err := model.Create(ctx, &record)
	if err != nil {
		return nil, fmt.Errorf("create notification sync: %w", err)
	}

	err = announceSyncs(ctx)
	if err != nil {
		return nil, err
	}

	return &record, nil
}

// RecentSyncFinished reports whether a sync finished recently. Exported as part of PLAN-0006.
func RecentSyncFinished(ctx context.Context) (bool, error) {
	last, err := model.Query[models.NotificationSync]().
		Scope(models.Finished).
		OrderByDesc("finished_at").
		OrderByDesc("id").
		First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("load last finished sync: %w", err)
	}

	return date.Now(ctx).Sub(*last.FinishedAt) < syncSkipWithin, nil
}

// LastFullSync loads the last full sync. Exported as part of PLAN-0006.
func LastFullSync(ctx context.Context) (models.NotificationSync, error) {
	sync, err := model.Query[models.NotificationSync]().
		Scope(models.Full).
		Scope(models.Finished).
		OrderByDesc("finished_at").
		OrderByDesc("id").
		First(ctx)
	if err != nil {
		return models.NotificationSync{}, fmt.Errorf("load last full sync: %w", err)
	}

	return sync, nil
}

// SaveSync saves a notification sync record. Exported as part of PLAN-0006.
func SaveSync(ctx context.Context, record *models.NotificationSync) error {
	ctx = context.WithoutCancel(ctx)

	err := model.Save(ctx, record)
	if err != nil {
		return fmt.Errorf("save notification sync: %w", err)
	}

	return announceSyncs(ctx)
}

// FinishSync finishes a notification sync record. Exported as part of PLAN-0006.
func FinishSync(ctx context.Context, record *models.NotificationSync, status, message string) error {
	now := date.Now(ctx)
	record.Status = status

	record.FinishedAt = &now

	if message == "" {
		record.Error = nil
	} else {
		record.Error = &message
	}

	return SaveSync(ctx, record)
}

// DiscardSync discards a notification sync record. Exported as part of PLAN-0006.
func DiscardSync(ctx context.Context, record *models.NotificationSync) error {
	ctx = context.WithoutCancel(ctx)

	err := model.Delete(ctx, record)
	if err != nil {
		return fmt.Errorf("delete notification sync: %w", err)
	}

	return announceSyncs(ctx)
}

func announceSyncs(ctx context.Context) error {
	err := event.Dispatch(ctx, events.NotificationSyncsChanged{})
	if err != nil {
		return fmt.Errorf("announce sync changes: %w", err)
	}

	return nil
}

// ShortError formats an error for sync records. Exported as part of PLAN-0006.
func ShortError(err error) string {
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
	if err != nil {
		return fmt.Errorf("prune notification syncs: %w", err)
	}

	if deleted == 0 {
		return nil
	}

	return announceSyncs(ctx)
}
