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

	"app/github"
	"app/models"
)

const (
	triageLookupsPerRun = 200
	concurrentLookups   = 4
)

// Lookup represents a notification subject lookup. Exported as part of PLAN-0006.
type Lookup struct {
	Notification models.Notification
	Subject      github.Subject
	Done         bool
}

// TriageRules holds ignored authors and settings. Exported as part of PLAN-0006.
type TriageRules struct {
	Authors  map[int64]string
	Settings models.Settings
}

// LoadTriageRules loads ignored authors and settings. Exported as part of PLAN-0006.
func LoadTriageRules(ctx context.Context) (TriageRules, error) {
	rules := TriageRules{Authors: map[int64]string{}}

	authors, err := model.Query[models.IgnoredAuthor]().Get(ctx)
	if err != nil {
		return rules, fmt.Errorf("list ignored authors: %w", err)
	}

	for _, author := range authors {
		rules.Authors[author.GitHubID] = author.Login
	}

	rules.Settings, err = models.CurrentSettings(ctx)
	if err != nil {
		return rules, fmt.Errorf("load settings: %w", err)
	}

	return rules, nil
}

func (r TriageRules) RefreshLogin(ctx context.Context, author github.User) error {
	login, ignored := r.Authors[author.ID]
	if !ignored || login == author.Login {
		return nil
	}

	r.Authors[author.ID] = author.Login

	_, err := model.Query[models.IgnoredAuthor]().
		WhereEq("github_id", author.ID).
		Update(ctx, db.Values{"login": author.Login, "avatar_url": author.AvatarURL})
	if err != nil {
		return fmt.Errorf("refresh ignored author %d: %w", author.ID, err)
	}

	return nil
}

func (r TriageRules) Dismisses(notification models.Notification, subject github.Subject) bool {
	if subject.Author != nil {
		if _, ignored := r.Authors[subject.Author.ID]; ignored {
			return true
		}
	}

	return dismissesPullRequest(r.Settings, notification, subject)
}

// LookUpSubjects looks up notification subjects. Exported as part of PLAN-0006.
func LookUpSubjects(ctx context.Context, gh *github.Client, notifications []models.Notification) ([]Lookup, error) {
	var rateLimited atomic.Bool

	found, err := task.Map(
		ctx,
		notifications,
		concurrentLookups,
		func(ctx context.Context, notification models.Notification) (Lookup, error) {
			item := Lookup{Notification: notification}
			if rateLimited.Load() {
				return item, nil
			}

			subject, err := gh.Subject(ctx, *notification.SubjectURL)

			switch {
			case err == nil:
				item.Subject, item.Done = subject, true
			case errors.Is(err, github.ErrSubjectUnavailable):
				item.Done = true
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

func dismissesPullRequest(settings models.Settings, notification models.Notification, subject github.Subject) bool {
	if notification.SubjectType != models.SubjectPullRequest || notification.IsDirectRequest() {
		return false
	}

	if subject.Merged {
		return settings.DismissMergedPullRequests
	}

	return settings.DismissClosedPullRequests && subject.State == models.StateClosed
}
