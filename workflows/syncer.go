package workflows

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/actions"
	"app/events"
	"app/github"
	"app/jobs"
	"app/models"
)

const triageLookupsPerRun = 200

type workflowSyncer struct {
	gh        *github.Client
	record    *models.NotificationSync
	details   models.NotificationSyncDetails
	changed   bool
	dismissed bool
	triaged   bool
	swept     bool
}

func newWorkflowSyncer(
	gh *github.Client,
	record *models.NotificationSync,
	details models.NotificationSyncDetails,
) *workflowSyncer {
	return &workflowSyncer{
		gh:      gh,
		record:  record,
		details: details,
	}
}

func (s *workflowSyncer) Dismiss(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}

	pending, err := model.Query[models.Notification]().
		WhereIn("id", ids).
		Scope(models.NotDismissed).
		Pluck[string](ctx, "id")
	if err != nil {
		return fmt.Errorf("list notifications to dismiss: %w", err)
	}

	dismissed, err := actions.Dismiss(ctx, model.Query[models.Notification]().WhereIn("id", pending))
	if err != nil {
		return fmt.Errorf("dismiss notifications: %w", err)
	}

	if dismissed == 0 {
		return nil
	}

	s.dismissed = true
	s.changed = true
	s.details.Dismissed = append(s.details.Dismissed, pending...)

	return nil
}

func (s *workflowSyncer) MarkDone(ctx context.Context, ids []string) error {
	marked, err := jobs.MarkReadThreadsDone(ctx, s.gh, ids)

	s.details.MarkedDone = append(s.details.MarkedDone, marked...)

	if len(marked) > 0 {
		s.changed = true
	}

	if err != nil {
		return fmt.Errorf("mark read threads done: %w", err)
	}

	return nil
}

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

func (s *workflowSyncer) triage(ctx context.Context) error {
	pending, err := model.Query[models.Notification]().
		Scope(models.AwaitingTriage).
		OrderByDesc("github_updated_at").
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return fmt.Errorf("list notifications awaiting triage: %w", err)
	}

	if len(pending) == 0 {
		return nil
	}

	var (
		ready   []jobs.Lookup
		unknown []models.Notification
	)

	for _, notification := range pending {
		switch {
		case !notification.HasAuthor():
			ready = append(ready, jobs.Lookup{Notification: notification, Done: true})
		case len(unknown) < triageLookupsPerRun:
			unknown = append(unknown, notification)
		default:
		}
	}

	found, err := jobs.LookUpSubjects(ctx, s.gh, unknown)
	if err != nil {
		return fmt.Errorf("look up subjects: %w", err)
	}

	rules, err := jobs.LoadTriageRules(ctx)
	if err != nil {
		return fmt.Errorf("load triage rules: %w", err)
	}

	for _, item := range append(ready, found...) {
		if !item.Done {
			continue
		}

		err := s.settle(ctx, rules, item)
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *workflowSyncer) settle(ctx context.Context, rules jobs.TriageRules, item jobs.Lookup) error {
	values := db.Values{
		"triaged_at":        item.Notification.GitHubUpdatedAt,
		"subject_state":     subjectState(item.Subject),
		"author_id":         nil,
		"author_login":      nil,
		"author_avatar_url": nil,
	}
	if item.Notification.SubjectType == models.SubjectPullRequest {
		values["draft"] = item.Subject.Draft
	}

	if author := item.Subject.Author; author != nil {
		values["author_id"] = author.ID
		values["author_login"] = author.Login
		values["author_avatar_url"] = author.AvatarURL

		err := rules.RefreshLogin(ctx, *author)
		if err != nil {
			return fmt.Errorf("refresh author login: %w", err)
		}
	}

	row := model.Query[models.Notification]().WhereEq("id", item.Notification.ID)

	if rules.Dismisses(item.Notification, item.Subject) {
		dismissed, err := actions.Dismiss(ctx, row)
		if err != nil {
			return fmt.Errorf("dismiss notification %s: %w", item.Notification.ID, err)
		}

		if dismissed > 0 {
			s.dismissed = true
			s.details.Dismissed = append(s.details.Dismissed, item.Notification.ID)
		}
	}

	_, err := row.Update(ctx, values)
	if err != nil {
		return fmt.Errorf("store triage for notification %s: %w", item.Notification.ID, err)
	}

	s.changed = true
	s.triaged = true

	return nil
}

func (s *workflowSyncer) cleanup(ctx context.Context) error {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}

	err = jobs.RunCleanup(ctx, s.gh, settings, s)
	if err != nil {
		return fmt.Errorf("run cleanup: %w", err)
	}

	return nil
}

func (s *workflowSyncer) markDismissedDone(ctx context.Context) error {
	for _, id := range s.details.Dismissed {
		err := ctx.Err()
		if err != nil {
			return fmt.Errorf("mark dismissed notifications done: %w", err)
		}

		notification, err := model.Query[models.Notification]().
			Scope(models.Dismissed).
			WhereEq("id", id).
			First(ctx)
		if db.IsNotFound(err) {
			continue
		}

		if err != nil {
			return fmt.Errorf("load dismissed notification %s: %w", id, err)
		}

		err = s.gh.MarkThreadDone(ctx, notification.ID)
		if github.IsRateLimited(err) {
			slog.WarnContext(ctx, "GitHub rate limit reached, remaining dismissals wait for the flush", "error", err)

			return nil
		}

		if err != nil {
			slog.WarnContext(ctx, "Marking a notification done failed", "id", notification.ID, "error", err)

			continue
		}

		pending := model.Query[models.Notification]().
			Scope(models.Dismissed).
			WhereEq("id", notification.ID).
			WhereEq("github_updated_at", notification.GitHubUpdatedAt)

		_, err = pending.Delete(ctx)
		if err != nil {
			return fmt.Errorf("delete dismissed notification %s: %w", notification.ID, err)
		}

		s.details.MarkedDone = append(s.details.MarkedDone, id)
		s.changed = true
	}

	return nil
}

func (s *workflowSyncer) persistProgress(ctx context.Context) error {
	if s.record == nil {
		return nil
	}

	s.record.Details = db.NewJSON(s.details)
	s.record.Full = s.record.Full || s.swept

	err := jobs.SaveSync(ctx, s.record)
	if err != nil {
		return fmt.Errorf("save sync progress: %w", err)
	}

	return nil
}

func (s *workflowSyncer) announce(ctx context.Context) error {
	if s.dismissed {
		pending, err := model.Query[models.Notification]().Scope(models.Dismissed).Exists(ctx)
		if err != nil {
			return fmt.Errorf("check pending dismissals: %w", err)
		}

		if pending {
			err := event.Dispatch(ctx, events.GitHubWritesPending{})
			if err != nil {
				return fmt.Errorf("announce pending github writes: %w", err)
			}
		}
	}

	if s.changed {
		err := event.Dispatch(ctx, events.NotificationsChanged{})
		if err != nil {
			return fmt.Errorf("announce notification changes: %w", err)
		}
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

func subjectState(subject github.Subject) *string {
	state := subject.State
	if subject.Merged {
		state = models.StateMerged
	}

	if state == "" {
		return nil
	}

	return &state
}
