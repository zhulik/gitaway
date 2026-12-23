package actions

import (
	"context"
	"errors"
	"fmt"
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

const (
	// githubViewer is the cache key for the authenticated GitHub account.
	githubViewer = "github:viewer"
	// viewerCacheTTL is how long the GitHub viewer stays cached.
	viewerCacheTTL = 24 * time.Hour
)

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
		return fmt.Errorf("list repositories to ignore: %w", err)
	}

	gh := services.From(ctx).GitHub

	var failures error

	for _, name := range slices.Compact(names) {
		err := gh.IgnoreRepository(ctx, name)
		if err != nil {
			failures = errors.Join(failures, err)

			if github.IsRateLimited(err) || ctx.Err() != nil {
				break
			}

			continue
		}

		_, err = Dismiss(ctx, model.Query[models.Notification]().WhereEq("repository", name))
		if err != nil {
			return fmt.Errorf("dismiss ignored repository %s: %w", name, err)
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
		return fmt.Errorf("find notification %s: %w", notificationID, err)
	}

	if notification.AuthorID == nil || notification.AuthorLogin == nil {
		return ErrUnknownAuthor
	}

	viewer, err := Viewer(ctx)
	if err != nil {
		return fmt.Errorf("look up github viewer: %w", err)
	}

	if viewer.ID == *notification.AuthorID {
		return ErrOwnAuthor
	}

	now := date.Now(ctx)

	err = db.Transaction(ctx, func(ctx context.Context) error {
		_, err = db.Table("ignored_authors").InsertOrIgnore(ctx, db.Values{
			"github_id":  *notification.AuthorID,
			"login":      *notification.AuthorLogin,
			"avatar_url": notification.AuthorAvatarURL,
			"created_at": now,
			"updated_at": now,
		})
		if err != nil {
			return fmt.Errorf("ignore author %d: %w", *notification.AuthorID, err)
		}

		_, err = Dismiss(ctx, model.Query[models.Notification]().WhereEq("author_id", *notification.AuthorID))
		if err != nil {
			return fmt.Errorf("dismiss ignored author %d: %w", *notification.AuthorID, err)
		}

		return announceDismissal(ctx)
	})
	if err != nil {
		return fmt.Errorf("ignore author: %w", err)
	}

	return nil
}

// Viewer returns the account the token belongs to.
func Viewer(ctx context.Context) (github.User, error) {
	viewer, err := cache.Remember(ctx, githubViewer, viewerCacheTTL, services.From(ctx).GitHub.Viewer)
	if err != nil {
		return github.User{}, fmt.Errorf("remember github viewer: %w", err)
	}

	return viewer, nil
}

// CachedViewerID returns nil until a sync has looked the viewer up, so pages
// never wait for GitHub.
func CachedViewerID(ctx context.Context) (*int64, error) {
	viewer, ok, err := cache.Get[github.User](ctx, githubViewer)
	if err != nil {
		return nil, fmt.Errorf("read cached github viewer: %w", err)
	}

	if !ok {
		return nil, err
	}

	return &viewer.ID, nil
}
