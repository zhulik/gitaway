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

type puller struct {
	gh    *github.Client
	state *syncState
}

type syncMode int

const (
	syncCatchUp syncMode = iota
	syncSweep
)

type pageWalk struct {
	cutoff   time.Time
	seen     []string
	hitKnown bool
}

func pullNotifications(ctx context.Context, gh *github.Client, state *syncState) error {
	syncPull := &puller{gh: gh, state: state}

	if state.Full {
		return syncPull.sweep(ctx)
	}

	missing, err := needsBackfillSweep(ctx)
	if err != nil {
		return err
	}

	if missing {
		return syncPull.sweep(ctx)
	}

	return syncPull.fetch(ctx)
}

func (p *puller) fetch(ctx context.Context) error {
	head, err := p.gh.NotificationsHead(ctx)
	if err != nil {
		return fmt.Errorf("fetch github notification head: %w", err)
	}

	if head.Newest == nil {
		return p.remove(ctx, model.Query[models.Notification]())
	}

	matches, err := headMatches(ctx, *head.Newest)
	if err != nil {
		return err
	}

	if !matches {
		reachedEnd, catchUpErr := p.catchUp(ctx)
		if catchUpErr != nil {
			return catchUpErr
		}

		if reachedEnd {
			return nil
		}
	}

	if !head.TotalKnown {
		return p.sweep(ctx)
	}

	localCount, err := model.Query[models.Notification]().Count(ctx)
	if err != nil {
		return fmt.Errorf("count stored notifications: %w", err)
	}

	if localCount != head.Total {
		return p.sweep(ctx)
	}

	return nil
}

func (p *puller) catchUp(ctx context.Context) (bool, error) {
	walk, err := p.syncPages(ctx, syncCatchUp)
	if err != nil {
		return false, err
	}

	if !walk.hitKnown {
		removeErr := p.remove(ctx, model.Query[models.Notification]().WhereNotIn("id", walk.seen))
		if removeErr != nil {
			return true, removeErr
		}

		return true, nil
	}

	err = p.remove(ctx, model.Query[models.Notification]().
		WhereGt("github_updated_at", walk.cutoff).
		WhereNotIn("id", walk.seen))
	if err != nil {
		return false, err
	}

	return false, nil
}

func (p *puller) sweep(ctx context.Context) error {
	p.state.Swept = true

	walk, err := p.syncPages(ctx, syncSweep)
	if err != nil {
		return err
	}

	return p.remove(ctx, model.Query[models.Notification]().WhereNotIn("id", walk.seen))
}

func (p *puller) syncPages(ctx context.Context, mode syncMode) (pageWalk, error) {
	var walk pageWalk

	for items, err := range p.gh.NotificationPages(ctx) {
		if err != nil {
			return pageWalk{}, fmt.Errorf("fetch github notifications: %w", err)
		}

		known, storeErr := p.store(ctx, items)
		if storeErr != nil {
			return pageWalk{}, storeErr
		}

		for _, item := range items {
			walk.seen = append(walk.seen, item.ID)

			if walk.cutoff.IsZero() || item.UpdatedAt.Before(walk.cutoff) {
				walk.cutoff = item.UpdatedAt
			}
		}

		if mode == syncCatchUp && known {
			walk.hitKnown = true

			break
		}
	}

	return walk, nil
}

func (p *puller) remove(ctx context.Context, query *model.Builder[models.Notification]) error {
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
		p.state.Changed = true
		p.state.Details.Removed = append(p.state.Details.Removed, ids...)
	}

	return nil
}

func (p *puller) store(ctx context.Context, items []github.Notification) (bool, error) {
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
			p.state.Changed = true
			p.state.Details.Imported = append(p.state.Details.Imported, item.ID)
		case updatedAt.Equal(item.UpdatedAt):
			hitKnown = true
		default:
			p.state.Changed = true
			p.state.Details.Updated = append(p.state.Details.Updated, item.ID)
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

func headMatches(ctx context.Context, newest github.Notification) (bool, error) {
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

func needsBackfillSweep(ctx context.Context) (bool, error) {
	missing, err := model.Query[models.Notification]().
		Scope(models.MissingAuthorSubjectURL).
		Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("check missing subject urls: %w", err)
	}

	if missing {
		return true, nil
	}

	missing, err = model.Query[models.Notification]().
		Scope(models.MissingPullRequestDraft).
		Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("check missing pull request drafts: %w", err)
	}

	return missing, nil
}
