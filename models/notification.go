package models

import (
	"time"

	"go.laravel.com/model"
)

type Notification struct {
	model.Model

	ID              string    `json:"id"`
	Reason          string    `json:"reason"`
	Unread          bool      `json:"unread"`
	SubjectTitle    string    `json:"subjectTitle"`
	SubjectType     string    `json:"subjectType"`
	HTMLURL         string    `json:"htmlUrl" db:"html_url"`
	Repository      string    `json:"repository"`
	RepositoryURL   string    `json:"repositoryUrl" db:"repository_url"`
	OwnerAvatarURL  string    `json:"ownerAvatarUrl" db:"owner_avatar_url"`
	Private         bool      `json:"private"`
	GitHubUpdatedAt time.Time `json:"updatedAt" db:"github_updated_at"`
	CreatedAt       time.Time `json:"-"`
	UpdatedAt       time.Time `json:"-"`
}
