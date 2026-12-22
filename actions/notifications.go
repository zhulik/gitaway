package actions

import (
	"context"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/github"
	"app/models"
	"app/services"
)

const (
	notificationsSyncLock = "notifications:sync"
	notificationsSyncedAt = "notifications:synced_at"
)

func SyncedAt(ctx context.Context) (*time.Time, error) {
	syncedAt, ok, err := cache.Get[time.Time](ctx, notificationsSyncedAt)
	if err != nil || !ok {
		return nil, err
	}

	return &syncedAt, nil
}

func SyncNotifications(ctx context.Context, full bool) error {
	return cache.Lock(notificationsSyncLock, 3*time.Minute).BlockRun(ctx, 2*time.Minute, func(ctx context.Context) error {
		s := syncer{gh: services.From(ctx).GitHub}
		if err := s.run(ctx, full); err != nil {
			return err
		}

		return cache.Put(ctx, notificationsSyncedAt, date.Now(ctx), 30*24*time.Hour)
	})
}

type syncer struct {
	gh *github.Client
}

func (s syncer) run(ctx context.Context, full bool) error {
	if full {
		return s.sweep(ctx)
	}

	total, totalKnown, newest, err := s.gh.NotificationsHead(ctx)
	if err != nil {
		return err
	}

	if newest == nil {
		_, err := model.Query[models.Notification]().Delete(ctx)
		return err
	}

	matches, err := s.headMatches(ctx, *newest)
	if err != nil {
		return err
	}

	if matches {
		if !totalKnown {
			return s.sweep(ctx)
		}

		localCount, err := model.Query[models.Notification]().Count(ctx)
		if err != nil {
			return err
		}
		if localCount == total {
			return nil
		}
		return s.sweep(ctx)
	}

	reachedEnd, err := s.catchUp(ctx)
	if err != nil {
		return err
	}
	if reachedEnd {
		return nil
	}

	if !totalKnown {
		return s.sweep(ctx)
	}

	localCount, err := model.Query[models.Notification]().Count(ctx)
	if err != nil {
		return err
	}
	if localCount != total {
		return s.sweep(ctx)
	}

	return nil
}

func (s syncer) headMatches(ctx context.Context, newest github.Notification) (bool, error) {
	stored, err := model.Query[models.Notification]().WhereEq("id", newest.ID).Get(ctx)
	if err != nil {
		return false, err
	}
	if len(stored) == 0 || !stored[0].GitHubUpdatedAt.Equal(newest.UpdatedAt) {
		return false, nil
	}

	newerCount, err := model.Query[models.Notification]().
		WhereGt("github_updated_at", newest.UpdatedAt).
		Count(ctx)
	if err != nil {
		return false, err
	}

	return newerCount == 0, nil
}

func (s syncer) catchUp(ctx context.Context) (bool, error) {
	var seen []string
	var cutoff time.Time
	reachedEnd := false

	for page := 1; ; page++ {
		items, hasNext, err := s.gh.NotificationsPage(ctx, page)
		if err != nil {
			return false, err
		}
		if len(items) == 0 {
			reachedEnd = true
			break
		}

		hitKnown, err := s.hasKnownUnchanged(ctx, items)
		if err != nil {
			return false, err
		}

		if _, err := model.Upsert(ctx, toNotificationModels(items), []string{"id"}); err != nil {
			return false, err
		}

		for _, item := range items {
			seen = append(seen, item.ID)
			if cutoff.IsZero() || item.UpdatedAt.Before(cutoff) {
				cutoff = item.UpdatedAt
			}
		}

		if hitKnown {
			break
		}
		if !hasNext {
			reachedEnd = true
			break
		}
	}

	if reachedEnd {
		_, err := model.Query[models.Notification]().WhereNotIn("id", seen).Delete(ctx)
		return true, err
	}

	_, err := model.Query[models.Notification]().
		WhereGt("github_updated_at", cutoff).
		WhereNotIn("id", seen).
		Delete(ctx)
	return false, err
}

func (s syncer) sweep(ctx context.Context) error {
	var seen []string

	for page := 1; ; page++ {
		items, hasNext, err := s.gh.NotificationsPage(ctx, page)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			break
		}

		if _, err := model.Upsert(ctx, toNotificationModels(items), []string{"id"}); err != nil {
			return err
		}

		for _, item := range items {
			seen = append(seen, item.ID)
		}

		if !hasNext {
			break
		}
	}

	_, err := model.Query[models.Notification]().WhereNotIn("id", seen).Delete(ctx)
	return err
}

func (s syncer) hasKnownUnchanged(ctx context.Context, items []github.Notification) (bool, error) {
	ids := make([]string, len(items))
	byID := make(map[string]time.Time, len(items))
	for i, item := range items {
		ids[i] = item.ID
		byID[item.ID] = item.UpdatedAt
	}

	existing, err := model.Query[models.Notification]().WhereIn("id", ids).Get(ctx)
	if err != nil {
		return false, err
	}

	for _, row := range existing {
		if updatedAt, ok := byID[row.ID]; ok && row.GitHubUpdatedAt.Equal(updatedAt) {
			return true, nil
		}
	}

	return false, nil
}

func toNotificationModels(items []github.Notification) []models.Notification {
	out := make([]models.Notification, len(items))
	for i, item := range items {
		out[i] = models.Notification{
			ID:              item.ID,
			Reason:          item.Reason,
			Unread:          item.Unread,
			SubjectTitle:    item.SubjectTitle,
			SubjectType:     item.SubjectType,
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
