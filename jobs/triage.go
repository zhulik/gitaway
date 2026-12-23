package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/task"

	"app/actions"
	"app/github"
	"app/models"
)

const (
	triageLookupsPerRun = 200
	concurrentLookups   = 4
)

type lookup struct {
	notification models.Notification
	subject      github.Subject
	done         bool
}

// triage looks up who opened each new or changed thread, then either makes the
// row visible or dismisses it. Rows it cannot get to wait for the next run.
// The unused first rules load is a fail-fast check, changed as part of PLAN-0003.
func (s *syncer) triage(ctx context.Context) error {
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
			// Author is known and this run already filled the lookup cap.
		}
	}

	found, err := lookUpSubjects(ctx, s.gh, unknown)
	if err != nil {
		return err
	}

	// The user may have ignored an author during the lookups...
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

// settle writes the lookup onto the row. Pull requests also store draft, which
// was implemented as part of PLAN-0001.
func (s *syncer) settle(ctx context.Context, rules triageRules, item lookup) error {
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

	// Dismiss first, so a filtered row is never visible in between...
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

type triageRules struct {
	authors  map[int64]string
	settings models.Settings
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

// lookUpSubjects fails open: a subject GitHub won't show us counts as looked
// up, with no author. Lookups that failed for now come back not done.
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
