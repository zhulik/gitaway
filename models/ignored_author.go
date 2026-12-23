package models

import (
	"time"

	"go.laravel.com/model"
)

// IgnoredAuthor is a GitHub account whose threads stay out of the inbox.
type IgnoredAuthor struct {
	model.Model

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"-"`
	AvatarURL *string   `db:"avatar_url"  json:"avatarUrl"`
	Login     string    `json:"login"`
	ID        int64     `json:"id"`
	GitHubID  int64     `db:"github_id"   json:"githubId"`
}
