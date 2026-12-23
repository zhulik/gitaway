package models

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const settingsID = 1

// Settings is the single row of cleanup rules for the inbox.
type Settings struct {
	model.Model

	CreatedAt                 time.Time `json:"-"`
	UpdatedAt                 time.Time `json:"-"`
	ID                        int64     `json:"-"`
	DismissMergedPullRequests bool      `json:"dismissMergedPullRequests"`
	DismissClosedPullRequests bool      `json:"dismissClosedPullRequests"`
	DismissReadNotifications  bool      `json:"dismissReadNotifications"`
}

// TableName returns the settings table, which is not the pluralized model name.
func (Settings) TableName() string {
	return "settings"
}

// CurrentSettings loads the single settings row, creating it on first use.
func CurrentSettings(ctx context.Context) (Settings, error) {
	settings, _, err := model.FirstOrCreate[Settings](ctx, db.Values{"id": settingsID}, nil)
	if err != nil {
		return Settings{}, fmt.Errorf("load settings: %w", err)
	}

	return settings, nil
}
