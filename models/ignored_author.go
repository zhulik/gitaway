package models

import (
	"time"

	"go.laravel.com/model"
)

// IgnoredAuthor is a GitHub account whose threads stay out of the inbox.
type IgnoredAuthor struct {
	model.Model

	ID        int64     `json:"id"`
	GitHubID  int64     `json:"githubId" db:"github_id"`
	Login     string    `json:"login"`
	AvatarURL *string   `json:"avatarUrl" db:"avatar_url"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"-"`
}
