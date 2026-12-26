package workflows

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/github"
	"app/jobs"
	"app/models"
)

func (s *workflowSyncer) pull(ctx context.Context) error {
	if s.record.Full {
		return s.sweep(ctx)
	}

	missing, err := missesSubjectURLs(ctx)
	if err != nil {
		return err
	}

	if !missing {
		missing, err = missesDraft(ctx)
		if err != nil {
			return err
		}
	}

	if missing {
		return s.sweep(ctx)
	}

	return s.fetch(ctx)
}

func (s *workflowSyncer) fetch(ctx context.Context) error {
	head, err := s.gh.NotificationsHead(ctx)
	if err != nil {
		return fmt.Errorf("fetch github notification head: %w", err)
	}

	if head.Newest == nil {
		return s.remove(ctx, model.Query[models.Notification]())
	}

	matches, err := s.headMatches(ctx, *head.Newest)
	if err != nil {
		return err
	}

	if !matches {
		reachedEnd, catchUpErr := s.catchUp(ctx)
		if catchUpErr != nil {
			return catchUpErr
		}

		if reachedEnd {
			return nil
		}
	}

	if !head.TotalKnown {
		return s.sweep(ctx)
	}

	localCount, err := model.Query[models.Notification]().Count(ctx)
	if err != nil {
		return fmt.Errorf("count stored notifications: %w", err)
	}

	if localCount != head.Total {
		return s.sweep(ctx)
	}

	return nil
}

func missesSubjectURLs(ctx context.Context) (bool, error) {
	missing, err := model.Query[models.Notification]().
		Scope(models.MissingAuthorSubjectURL).
		Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("check missing subject urls: %w", err)
	}

	return missing, nil
}

func missesDraft(ctx context.Context) (bool, error) {
	missing, err := model.Query[models.Notification]().
		Scope(models.MissingPullRequestDraft).
		Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("check missing pull request drafts: %w", err)
	}

	return missing, nil
}

func (s *workflowSyncer) headMatches(ctx context.Context, newest github.Notification) (bool, error) {
	stored, err := model.Query[models.Notification]().WhereEq("id", newest.ID).Get(ctx)
	if err != nil {
		return false, fmt.Errorf("load newest stored notification: %w", err)
	}

	if len(stored) == 0 || !stored[0].GitHubUpdatedAt.Equal(newest.UpdatedAt) {
		return false, nil
	}

	newerCount, err := model.Query[models.Notification]().
		WhereGt("github_updated_at", newest.UpdatedAt).
		Count(ctx)
	if err != nil {
		return false, fmt.Errorf("count newer stored notifications: %w", err)
	}

	return newerCount == 0, nil
}

func (s *workflowSyncer) catchUp(ctx context.Context) (bool, error) {
	var (
		seen   []string
		cutoff time.Time
	)

	reachedEnd := false

	for page := 1; ; page++ {
		items, hasNext, err := s.gh.NotificationsPage(ctx, page)
		if err != nil {
			return false, fmt.Errorf("fetch github notifications page %d: %w", page, err)
		}

		if len(items) == 0 {
			reachedEnd = true

			break
		}

		hitKnown, err := s.store(ctx, items)
		if err != nil {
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
		err := s.remove(ctx, model.Query[models.Notification]().WhereNotIn("id", seen))
		if err != nil {
			return true, err
		}

		return true, nil
	}

	err := s.remove(ctx, model.Query[models.Notification]().
		WhereGt("github_updated_at", cutoff).
		WhereNotIn("id", seen))
	if err != nil {
		return false, err
	}

	return false, nil
}

func (s *workflowSyncer) sweep(ctx context.Context) error {
	s.swept = true

	var seen []string

	for page := 1; ; page++ {
		items, hasNext, err := s.gh.NotificationsPage(ctx, page)
		if err != nil {
			return fmt.Errorf("fetch github notifications page %d: %w", page, err)
		}

		if len(items) == 0 {
			break
		}

		_, err = s.store(ctx, items)
		if err != nil {
			return err
		}

		for _, item := range items {
			seen = append(seen, item.ID)
		}

		if !hasNext {
			break
		}
	}

	return s.remove(ctx, model.Query[models.Notification]().WhereNotIn("id", seen))
}

func (s *workflowSyncer) remove(ctx context.Context, query *model.Builder[models.Notification]) error {
	ids, err := query.Pluck[string](ctx, "id")
	if err != nil {
		return fmt.Errorf("list notifications to remove: %w", err)
	}

	if len(ids) == 0 {
		return nil
	}

	removed, err := model.Query[models.Notification]().WhereIn("id", ids).Delete(ctx)
	if err != nil {
		return fmt.Errorf("remove notifications: %w", err)
	}

	if removed > 0 {
		s.changed = true
		s.details.Removed = append(s.details.Removed, ids...)
	}

	return nil
}

func (s *workflowSyncer) store(ctx context.Context, items []github.Notification) (bool, error) {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}

	stored, err := model.Query[models.Notification]().WhereIn("id", ids).Get(ctx)
	if err != nil {
		return false, fmt.Errorf("load stored notifications: %w", err)
	}

	storedAt := make(map[string]time.Time, len(stored))
	for _, row := range stored {
		storedAt[row.ID] = row.GitHubUpdatedAt
	}

	hitKnown := false

	var active []string

	for _, item := range items {
		updatedAt, known := storedAt[item.ID]

		switch {
		case !known:
			s.changed = true
			s.details.Imported = append(s.details.Imported, item.ID)
		case updatedAt.Equal(item.UpdatedAt):
			hitKnown = true
		default:
			s.changed = true
			s.details.Updated = append(s.details.Updated, item.ID)
			active = append(active, item.ID)
		}
	}

	_, err = model.Upsert(ctx, jobs.ToNotificationModels(items), []string{"id"}, jobs.SyncedColumns...)
	if err != nil {
		return false, fmt.Errorf("upsert notifications: %w", err)
	}

	_, err = model.Query[models.Notification]().
		Scope(models.Dismissed).
		WhereIn("id", active).
		Update(ctx, db.Values{"dismissed_at": nil, "done_attempts": 0, "triaged_at": nil})
	if err != nil {
		return false, fmt.Errorf("revive dismissed notifications: %w", err)
	}

	return hitKnown, nil
}
