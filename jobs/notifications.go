package jobs

import (
	"app/github"
	"app/models"
)

// syncedColumns are the ones GitHub's list owns. Triage and dismissals own the
// others, so an upsert must not reset them.
var syncedColumns = []string{
	"reason", "unread", "subject_title", "subject_type", "subject_url", "html_url",
	"repository", "repository_url", "owner_avatar_url", "private", "github_updated_at",
}

func toNotificationModels(items []github.Notification) []models.Notification {
	out := make([]models.Notification, len(items))

	for index, item := range items {
		var subjectURL *string
		if item.SubjectURL != "" {
			subjectURL = &item.SubjectURL
		}

		out[index] = models.Notification{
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
