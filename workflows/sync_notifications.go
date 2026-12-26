package workflows

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/task"
	"go.laravel.com/workflow"

	"app/actions"
	"app/events"
	"app/github"
	"app/jobs"
	"app/models"
	"app/services"
)

const (
	fullSyncEvery       = 30 * time.Minute
	syncTimeout         = 50 * time.Second
	triageLookupsPerRun = 200
	concurrentLookups   = 4
)

// SyncNotifications pulls unread GitHub notifications into PostgreSQL as a
// durable workflow. Refactored from jobs.SyncNotifications as part of PLAN-0006.
type SyncNotifications struct {
	Refresh bool `json:"refresh"`
}

// WorkflowName returns the stable workflow name stored with each run.
func (SyncNotifications) WorkflowName() string {
	return "notifications.sync"
}

// WorkflowOptions routes notification sync advances to the workflows queue.
func (SyncNotifications) WorkflowOptions() workflow.Options {
	return workflow.Options{
		Queue: "workflows",
	}
}

type syncState struct {
	Details       models.NotificationSyncDetails `json:"details"`
	RecordID      int64                          `json:"recordId"`
	Full          bool                           `json:"full"`
	ScheduledFull bool                           `json:"scheduledFull"`
	Skipped       bool                           `json:"skipped"`
	Swept         bool                           `json:"swept"`
	Changed       bool                           `json:"changed"`
	Dismissed     bool                           `json:"dismissed"`
	Triaged       bool                           `json:"triaged"`
}

// Handle runs the notification sync across cohesive single-try steps.
// Refactored as part of PLAN-0006.
func (s SyncNotifications) Handle(run *workflow.Run) error {
	state, err := s.stepStart(run)
	if err != nil {
		return err
	}

	if state.Skipped {
		return nil
	}

	syncErr := s.runBody(run, &state)
	if syncErr != nil {
		_ = s.runMarkDoneAndFinish(run, &state, syncErr)

		return syncErr
	}

	err = s.stepMarkDone(run, &state)
	if err != nil {
		_ = s.runFinish(run, &state, err)

		return err
	}

	return s.runFinish(run, &state, nil)
}

func (s SyncNotifications) runBody(run *workflow.Run, state *syncState) error {
	err := s.stepPull(run, state)
	if err != nil {
		return err
	}

	s.stepViewer(run)

	err = s.stepTriage(run, state)
	if err != nil {
		return err
	}

	if state.ScheduledFull || state.Details.Worked() || state.Triaged {
		return s.stepCleanup(run, state)
	}

	return nil
}

func (s SyncNotifications) stepStart(run *workflow.Run) (syncState, error) {
	state, err := run.Step("start", func(ctx context.Context) (syncState, error) {
		record, err := jobs.StartSync(ctx, s.Refresh)
		if err != nil {
			return syncState{}, fmt.Errorf("start sync: %w", err)
		}

		state := syncState{
			RecordID: record.ID,
			Full:     record.Full,
			Details:  models.EmptySyncDetails(),
		}

		if !s.Refresh {
			skip, skipErr := jobs.RecentSyncFinished(ctx)
			if skipErr != nil {
				return state, fmt.Errorf("check recent sync: %w", skipErr)
			}

			if skip {
				state.Skipped = true
				_ = jobs.DiscardSync(ctx, record)

				return state, nil
			}
		}

		full, scheduledFull, err := s.shouldSweep(ctx)
		if err != nil {
			return state, err
		}

		state.ScheduledFull = scheduledFull

		if full && !record.Full {
			record.Full = true
			state.Full = true
			_ = jobs.SaveSync(ctx, record)
		}

		return state, nil
	}, workflow.Tries(1), workflow.Timeout(syncTimeout))
	if err != nil {
		return syncState{}, fmt.Errorf("start step: %w", err)
	}

	return state, nil
}

func (s SyncNotifications) stepPull(run *workflow.Run, state *syncState) error {
	recordID := state.RecordID

	next, err := run.Step("pull", func(ctx context.Context) (syncState, error) {
		record, err := model.Find[models.NotificationSync](ctx, recordID)
		if err != nil {
			return *state, fmt.Errorf("load notification sync %d: %w", recordID, err)
		}

		sync := newWorkflowSyncer(services.From(ctx).GitHub, &record, state.Details)
		sync.swept = state.Swept

		runErr := sync.pull(ctx)
		_ = sync.persistProgress(ctx)

		updated := *state
		updated.Swept = sync.swept
		updated.Changed = updated.Changed || sync.changed
		updated.Details = sync.details

		if sync.swept && !record.Full {
			record.Full = true
			updated.Full = true
			_ = jobs.SaveSync(ctx, &record)
		}

		return updated, runErr
	}, workflow.Tries(1), workflow.Timeout(syncTimeout))
	if err != nil {
		return fmt.Errorf("pull step: %w", err)
	}

	*state = next

	return nil
}

func (SyncNotifications) stepViewer(run *workflow.Run) {
	_, _ = run.Step("viewer", func(ctx context.Context) (struct{}, error) {
		_, err := actions.Viewer(ctx)
		if err != nil {
			slog.WarnContext(ctx, "Looking up the GitHub user failed", "error", err)
		}

		return struct{}{}, nil
	}, workflow.Tries(1), workflow.Timeout(syncTimeout))
}

func (SyncNotifications) stepTriage(run *workflow.Run, state *syncState) error {
	recordID := state.RecordID

	next, err := run.Step("triage", func(ctx context.Context) (syncState, error) {
		record, err := model.Find[models.NotificationSync](ctx, recordID)
		if err != nil {
			return *state, fmt.Errorf("load notification sync %d: %w", recordID, err)
		}

		sync := newWorkflowSyncer(services.From(ctx).GitHub, &record, state.Details)

		triageErr := sync.triage(ctx)
		_ = sync.persistProgress(ctx)

		updated := *state
		updated.Changed = updated.Changed || sync.changed
		updated.Dismissed = updated.Dismissed || sync.dismissed
		updated.Triaged = updated.Triaged || sync.triaged
		updated.Details = sync.details

		return updated, triageErr
	}, workflow.Tries(1), workflow.Timeout(syncTimeout))
	if err != nil {
		return fmt.Errorf("triage step: %w", err)
	}

	*state = next

	return nil
}

func (SyncNotifications) stepCleanup(run *workflow.Run, state *syncState) error {
	recordID := state.RecordID

	next, err := run.Step("cleanup", func(ctx context.Context) (syncState, error) {
		record, err := model.Find[models.NotificationSync](ctx, recordID)
		if err != nil {
			return *state, fmt.Errorf("load notification sync %d: %w", recordID, err)
		}

		sync := newWorkflowSyncer(services.From(ctx).GitHub, &record, state.Details)

		settings, err := models.CurrentSettings(ctx)
		if err != nil {
			return *state, fmt.Errorf("load settings: %w", err)
		}

		cleanupErr := jobs.RunCleanup(ctx, sync.gh, settings, sync)
		_ = sync.persistProgress(ctx)

		updated := *state
		updated.Changed = updated.Changed || sync.changed
		updated.Dismissed = updated.Dismissed || sync.dismissed
		updated.Details = sync.details

		if cleanupErr != nil {
			return updated, fmt.Errorf("run cleanup: %w", cleanupErr)
		}

		return updated, nil
	}, workflow.Tries(1), workflow.Timeout(syncTimeout))
	if err != nil {
		return fmt.Errorf("cleanup step: %w", err)
	}

	*state = next

	return nil
}

func (SyncNotifications) stepMarkDone(run *workflow.Run, state *syncState) error {
	recordID := state.RecordID

	next, err := run.Step("mark_done", func(ctx context.Context) (syncState, error) {
		record, err := model.Find[models.NotificationSync](ctx, recordID)
		if err != nil {
			return *state, fmt.Errorf("load notification sync %d: %w", recordID, err)
		}

		sync := newWorkflowSyncer(services.From(ctx).GitHub, &record, state.Details)

		markErr := sync.markDismissedDone(ctx)

		updated := *state
		updated.Changed = updated.Changed || sync.changed
		updated.Details = sync.details

		return updated, markErr
	}, workflow.Tries(1), workflow.Timeout(syncTimeout))
	if err != nil {
		return fmt.Errorf("mark_done step: %w", err)
	}

	*state = next

	return nil
}

func (s SyncNotifications) shouldSweep(ctx context.Context) (bool, bool, error) {
	if s.Refresh {
		return true, false, nil
	}

	last, err := jobs.LastFullSync(ctx)
	if db.IsNotFound(err) {
		return true, true, nil
	}

	if err != nil {
		return false, false, fmt.Errorf("load last full sync: %w", err)
	}

	at := last.StartedAt
	if last.FinishedAt != nil {
		at = *last.FinishedAt
	}

	if !date.Now(ctx).Before(at.Add(fullSyncEvery)) {
		return true, true, nil
	}

	return false, false, nil
}

func (s SyncNotifications) runMarkDoneAndFinish(run *workflow.Run, state *syncState, originalErr error) error {
	_, _ = run.Step("mark_done", func(ctx context.Context) (struct{}, error) {
		record, err := model.Find[models.NotificationSync](ctx, state.RecordID)
		if err != nil {
			return struct{}{}, fmt.Errorf("load notification sync %d: %w", state.RecordID, err)
		}

		syncer := newWorkflowSyncer(services.From(ctx).GitHub, &record, state.Details)
		_ = syncer.markDismissedDone(ctx)

		return struct{}{}, nil
	}, workflow.Tries(1), workflow.Timeout(syncTimeout))

	return s.runFinish(run, state, originalErr)
}

func (s SyncNotifications) runFinish(run *workflow.Run, state *syncState, originalErr error) error {
	_, err := run.Step("finish", func(ctx context.Context) (struct{}, error) {
		record, err := model.Find[models.NotificationSync](ctx, state.RecordID)
		if err != nil {
			return struct{}{}, fmt.Errorf("load notification sync %d: %w", state.RecordID, err)
		}

		if originalErr != nil {
			_ = jobs.FinishSync(ctx, &record, models.SyncFailed, jobs.ShortError(originalErr))

			return struct{}{}, nil //nolint:nilerr // originalErr is returned by Handle after recording the failure
		}

		syncer := newWorkflowSyncer(services.From(ctx).GitHub, &record, state.Details)
		syncer.changed = state.Changed
		syncer.dismissed = state.Dismissed
		_ = syncer.announce(ctx)

		if !state.Changed && !state.Details.Worked() && !state.Full {
			_ = jobs.DiscardSync(ctx, &record)

			return struct{}{}, nil
		}

		status := models.SyncSucceeded
		_ = jobs.FinishSync(ctx, &record, status, "")

		return struct{}{}, nil
	}, workflow.Tries(1), workflow.Timeout(syncTimeout))
	if err != nil {
		return fmt.Errorf("finish step: %w", err)
	}

	return nil
}

type workflowSyncer struct {
	gh        *github.Client
	record    *models.NotificationSync
	details   models.NotificationSyncDetails
	changed   bool
	dismissed bool
	triaged   bool
	swept     bool
}

type lookup struct {
	notification models.Notification
	subject      github.Subject
	done         bool
}

type triageRules struct {
	authors  map[int64]string
	settings models.Settings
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
		Scope(models.NotTriaged).
		Scope(models.MissingSubjectURL).
		WhereIn("subject_type", []string{
			models.SubjectPullRequest, models.SubjectIssue, models.SubjectCommit, models.SubjectRelease,
		}).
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

	_, err = loadTriageRules(ctx)
	if err != nil {
		return err
	}

	var (
		rules   triageRules
		ready   []lookup
		unknown []models.Notification
	)

	for _, notification := range pending {
		switch {
		case !notification.HasAuthor():
			ready = append(ready, lookup{notification: notification, done: true})
		case len(unknown) < triageLookupsPerRun:
			unknown = append(unknown, notification)
		default:
		}
	}

	found, err := lookUpSubjects(ctx, s.gh, unknown)
	if err != nil {
		return err
	}

	rules, err = loadTriageRules(ctx)
	if err != nil {
		return err
	}

	for _, l := range append(ready, found...) {
		if !l.done {
			continue
		}

		err := s.settle(ctx, rules, l)
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *workflowSyncer) settle(ctx context.Context, rules triageRules, item lookup) error {
	values := db.Values{
		"triaged_at":        item.notification.GitHubUpdatedAt,
		"subject_state":     subjectState(item.subject),
		"author_id":         nil,
		"author_login":      nil,
		"author_avatar_url": nil,
	}
	if item.notification.SubjectType == models.SubjectPullRequest {
		values["draft"] = item.subject.Draft
	}

	if author := item.subject.Author; author != nil {
		values["author_id"] = author.ID
		values["author_login"] = author.Login
		values["author_avatar_url"] = author.AvatarURL

		err := rules.refreshLogin(ctx, *author)
		if err != nil {
			return err
		}
	}

	row := model.Query[models.Notification]().WhereEq("id", item.notification.ID)

	if rules.dismisses(item.notification, item.subject) {
		dismissed, err := actions.Dismiss(ctx, row)
		if err != nil {
			return fmt.Errorf("dismiss notification %s: %w", item.notification.ID, err)
		}

		if dismissed > 0 {
			s.dismissed = true
			s.details.Dismissed = append(s.details.Dismissed, item.notification.ID)
		}
	}

	_, err := row.Update(ctx, values)
	if err != nil {
		return fmt.Errorf("store triage for notification %s: %w", item.notification.ID, err)
	}

	s.changed = true
	s.triaged = true

	return nil
}

func loadTriageRules(ctx context.Context) (triageRules, error) {
	rules := triageRules{authors: map[int64]string{}}

	authors, err := model.Query[models.IgnoredAuthor]().Get(ctx)
	if err != nil {
		return rules, fmt.Errorf("list ignored authors: %w", err)
	}

	for _, author := range authors {
		rules.authors[author.GitHubID] = author.Login
	}

	rules.settings, err = models.CurrentSettings(ctx)
	if err != nil {
		return rules, fmt.Errorf("load settings: %w", err)
	}

	return rules, nil
}

func (r triageRules) dismisses(notification models.Notification, subject github.Subject) bool {
	if subject.Author != nil {
		if _, ignored := r.authors[subject.Author.ID]; ignored {
			return true
		}
	}

	return dismissesPullRequest(r.settings, notification, subject)
}

func (r triageRules) refreshLogin(ctx context.Context, author github.User) error {
	login, ignored := r.authors[author.ID]
	if !ignored || login == author.Login {
		return nil
	}

	r.authors[author.ID] = author.Login

	_, err := model.Query[models.IgnoredAuthor]().
		WhereEq("github_id", author.ID).
		Update(ctx, db.Values{"login": author.Login, "avatar_url": author.AvatarURL})
	if err != nil {
		return fmt.Errorf("refresh ignored author %d: %w", author.ID, err)
	}

	return nil
}

func dismissesPullRequest(settings models.Settings, notification models.Notification, subject github.Subject) bool {
	if notification.SubjectType != models.SubjectPullRequest || notification.IsDirectRequest() {
		return false
	}

	if subject.Merged {
		return settings.DismissMergedPullRequests
	}

	return settings.DismissClosedPullRequests && subject.State == models.StateClosed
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

func lookUpSubjects(ctx context.Context, gh *github.Client, notifications []models.Notification) ([]lookup, error) {
	var rateLimited atomic.Bool

	found, err := task.Map(
		ctx,
		notifications,
		concurrentLookups,
		func(ctx context.Context, notification models.Notification) (lookup, error) {
			item := lookup{notification: notification}
			if rateLimited.Load() {
				return item, nil
			}

			subject, err := gh.Subject(ctx, *notification.SubjectURL)

			switch {
			case err == nil:
				item.subject, item.done = subject, true
			case errors.Is(err, github.ErrSubjectUnavailable):
				item.done = true
			case ctx.Err() != nil:
				return item, fmt.Errorf("look up notification subjects: %w", ctx.Err())
			default:
				if github.IsRateLimited(err) {
					rateLimited.Store(true)
				}

				slog.WarnContext(
					ctx,
					"Looking up a notification's subject failed",
					"id", notification.ID,
					"error", err,
				)
			}

			return item, nil
		},
	)
	if err != nil {
		return nil, fmt.Errorf("look up notification subjects: %w", err)
	}

	return found, nil
}

func (s *workflowSyncer) markDismissedDone(ctx context.Context) error {
	if len(s.details.Dismissed) == 0 {
		return nil
	}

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

	return s.persistProgress(ctx)
}
