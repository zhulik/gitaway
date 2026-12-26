package workflows

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/github"
	"app/jobs"
	"app/models"
)

const triageLookupsPerRun = 200

func triageNotifications(ctx context.Context, gh *github.Client, state *syncState) error {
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

	found, err := jobs.LookUpSubjects(ctx, gh, unknown)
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

		err := settleNotification(ctx, state, rules, item)
		if err != nil {
			return err
		}
	}

	return nil
}

func settleNotification(ctx context.Context, state *syncState, rules jobs.TriageRules, item jobs.Lookup) error {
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
			state.Dismissed = true
			state.Details.Dismissed = append(state.Details.Dismissed, item.Notification.ID)
		}
	}

	_, err := row.Update(ctx, values)
	if err != nil {
		return fmt.Errorf("store triage for notification %s: %w", item.Notification.ID, err)
	}

	state.Changed = true
	state.Triaged = true

	return nil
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
