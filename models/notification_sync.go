package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	// SyncRunning is the status of a sync that has started and not finished.
	SyncRunning = "running"
	// SyncSucceeded is the status of a sync that finished without error.
	SyncSucceeded = "succeeded"
	// SyncFailed is the status of a sync that finished with an error.
	SyncFailed = "failed"
)

// NotificationSyncDetails lists the notification IDs a sync imported, updated,
// removed, dismissed, or marked done.
type NotificationSyncDetails struct {
	Imported   []string `json:"imported"`
	Updated    []string `json:"updated"`
	Removed    []string `json:"removed"`
	Dismissed  []string `json:"dismissed"`
	MarkedDone []string `json:"markedDone"`
}

// EmptySyncDetails returns sync details whose lists are empty rather than nil.
func EmptySyncDetails() NotificationSyncDetails {
	return NotificationSyncDetails{
		Imported:   []string{},
		Updated:    []string{},
		Removed:    []string{},
		Dismissed:  []string{},
		MarkedDone: []string{},
	}
}

// NotificationSync is one recorded run of the GitHub notification sync.
type NotificationSync struct {
	model.Model

	StartedAt  time.Time                        `db:"started_at"  json:"startedAt"`
	CreatedAt  time.Time                        `json:"-"`
	UpdatedAt  time.Time                        `json:"-"`
	FinishedAt *time.Time                       `db:"finished_at" json:"finishedAt"`
	Error      *string                          `json:"error"`
	Status     string                           `json:"status"`
	Details    db.JSON[NotificationSyncDetails] `json:"details"`
	ID         int64                            `json:"id"`
	Full       bool                             `json:"full"`
}

// Worked reports whether the sync imported, updated, removed, or dismissed
// any notifications.
func (d NotificationSyncDetails) Worked() bool {
	return len(d.Imported)+len(d.Updated)+len(d.Removed)+len(d.Dismissed) > 0
}

// Finished matches syncs that have a finished_at timestamp.
func Finished[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereNotNull[T]("finished_at")(q)
}

// Full matches syncs that swept the whole GitHub inbox.
func Full[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereEq[T]("full", true)(q)
}
