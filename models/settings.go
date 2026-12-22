package models

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const settingsID = 1

type Settings struct {
	model.Model

	ID                        int64     `json:"-"`
	DismissMergedPullRequests bool      `json:"dismissMergedPullRequests"`
	DismissClosedPullRequests bool      `json:"dismissClosedPullRequests"`
	DismissReadNotifications  bool      `json:"dismissReadNotifications"`
	CreatedAt                 time.Time `json:"-"`
	UpdatedAt                 time.Time `json:"-"`
}

func (Settings) TableName() string {
	return "settings"
}

// CurrentSettings loads the single settings row, creating it on first use.
func CurrentSettings(ctx context.Context) (Settings, error) {
	settings, _, err := model.FirstOrCreate[Settings](ctx, db.Values{"id": settingsID}, nil)

	return settings, err
}
