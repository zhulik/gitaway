package actions

import (
	"context"
	"errors"
	"slices"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/github"
	"app/models"
	"app/services"
)

const githubViewer = "github:viewer"

var (
	// ErrUnknownAuthor means the notification is gone or has no known author.
	ErrUnknownAuthor = errors.New("the notification is gone or has no known author")
	// ErrOwnAuthor means the user tried to ignore their own GitHub account.
	ErrOwnAuthor = errors.New("you can't ignore yourself")
)

// IgnoreRepositories makes GitHub stop notifying the user about the
// repositories of the given notifications, and dismisses everything they sent.
// A repository GitHub refuses to ignore keeps its notifications.
func IgnoreRepositories(ctx context.Context, notificationIDs []string) error {
	names, err := model.Query[models.Notification]().
		WhereIn("id", notificationIDs).
		OrderBy("repository").
		Pluck[string](ctx, "repository")
	if err != nil {
		return err
	}

	gh := services.From(ctx).GitHub
	var failures error
	for _, name := range slices.Compact(names) {
		if err := gh.IgnoreRepository(ctx, name); err != nil {
			failures = errors.Join(failures, err)
			if github.IsRateLimited(err) || ctx.Err() != nil {
				break
			}
			continue
		}
		if _, err := Dismiss(ctx, model.Query[models.Notification]().WhereEq("repository", name)); err != nil {
			return err
		}
	}

	return errors.Join(failures, announceDismissal(ctx))
}

// IgnoreAuthor ignores whoever opened the notification's subject and dismisses
// every notification on their threads.
func IgnoreAuthor(ctx context.Context, notificationID string) error {
	notification, err := model.Find[models.Notification](ctx, notificationID)
	if db.IsNotFound(err) {
		return ErrUnknownAuthor
	}
	if err != nil {
		return err
	}
	if notification.AuthorID == nil || notification.AuthorLogin == nil {
		return ErrUnknownAuthor
	}

	viewer, err := Viewer(ctx)
	if err != nil {
		return err
	}
	if viewer.ID == *notification.AuthorID {
		return ErrOwnAuthor
	}

	now := date.Now(ctx)

	return db.Transaction(ctx, func(ctx context.Context) error {
		_, err := db.Table("ignored_authors").InsertOrIgnore(ctx, db.Values{
			"github_id":  *notification.AuthorID,
			"login":      *notification.AuthorLogin,
			"avatar_url": notification.AuthorAvatarURL,
			"created_at": now,
			"updated_at": now,
		})
		if err != nil {
			return err
		}
		if _, err := Dismiss(ctx, model.Query[models.Notification]().WhereEq("author_id", *notification.AuthorID)); err != nil {
			return err
		}

		return announceDismissal(ctx)
	})
}

// Viewer returns the account the token belongs to.
func Viewer(ctx context.Context) (github.User, error) {
	return cache.Remember(ctx, githubViewer, 24*time.Hour, services.From(ctx).GitHub.Viewer)
}

// CachedViewerID returns nil until a sync has looked the viewer up, so pages
// never wait for GitHub.
func CachedViewerID(ctx context.Context) (*int64, error) {
	viewer, ok, err := cache.Get[github.User](ctx, githubViewer)
	if err != nil || !ok {
		return nil, err
	}

	return &viewer.ID, nil
}
