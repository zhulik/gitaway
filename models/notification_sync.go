package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	SyncRunning   = "running"
	SyncSucceeded = "succeeded"
	SyncFailed    = "failed"
)

type NotificationSyncDetails struct {
	Imported   []string `json:"imported"`
	Updated    []string `json:"updated"`
	Removed    []string `json:"removed"`
	Dismissed  []string `json:"dismissed"`
	MarkedDone []string `json:"markedDone"`
}

func EmptySyncDetails() NotificationSyncDetails {
	return NotificationSyncDetails{
		Imported:   []string{},
		Updated:    []string{},
		Removed:    []string{},
		Dismissed:  []string{},
		MarkedDone: []string{},
	}
}

type NotificationSync struct {
	model.Model

	ID         int64                            `json:"id"`
	Full       bool                             `json:"full"`
	Status     string                           `json:"status"`
	StartedAt  time.Time                        `json:"startedAt" db:"started_at"`
	FinishedAt *time.Time                       `json:"finishedAt" db:"finished_at"`
	Error      *string                          `json:"error"`
	Details    db.JSON[NotificationSyncDetails] `json:"details"`
	CreatedAt  time.Time                        `json:"-"`
	UpdatedAt  time.Time                        `json:"-"`
}

func (d NotificationSyncDetails) Worked() bool {
	return len(d.Imported)+len(d.Updated)+len(d.Removed)+len(d.Dismissed) > 0
}

func Finished[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereNotNull[T]("finished_at")(q)
}

func Full[T any](q *model.Builder[T]) *model.Builder[T] {
	return whereEq[T]("full", true)(q)
}
