package github

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	gh "github.com/google/go-github/v93/github"
)

// ErrNotRepositoryName means a repository full name is not owner/name.
var ErrNotRepositoryName = errors.New("github: not an owner/name repository")

// ThreadUnread reports whether the thread has activity the user hasn't seen.
func (c *Client) ThreadUnread(ctx context.Context, id string) (bool, error) {
	err := c.ready()
	if err != nil {
		return false, err
	}

	thread, _, err := c.api.Activity.GetThread(ctx, id)
	if err != nil {
		return false, fmt.Errorf("github: fetch thread %s: %w", id, err)
	}

	return thread.GetUnread(), nil
}

// MarkThreadDone removes the thread from the inbox. A thread that is already
// gone counts as done.
func (c *Client) MarkThreadDone(ctx context.Context, id string) error {
	err := c.ready()
	if err != nil {
		return err
	}

	err = c.write(ctx, func() error {
		_, err := c.api.Activity.MarkThreadDone(ctx, id)
		if err != nil {
			return fmt.Errorf("github: mark thread %s done: %w", id, err)
		}

		return nil
	})
	if err != nil && !isNotFound(err) {
		return fmt.Errorf("github: mark thread %s done: %w", id, err)
	}

	return nil
}

// IgnoreRepository stops every notification from the repository, mentions
// included.
func (c *Client) IgnoreRepository(ctx context.Context, fullName string) error {
	owner, repo, err := c.repository(fullName)
	if err != nil {
		return err
	}

	err = c.write(ctx, func() error {
		_, _, err := c.api.Activity.SetRepositorySubscription(ctx, owner, repo, &gh.Subscription{Ignored: new(true)})
		if err != nil {
			return fmt.Errorf("github: ignore %s: %w", fullName, err)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("github: ignore %s: %w", fullName, err)
	}

	return nil
}

func (c *Client) repository(fullName string) (string, string, error) {
	err := c.ready()
	if err != nil {
		return "", "", err
	}

	owner, repo, ok := strings.Cut(fullName, "/")
	if !ok || owner == "" || repo == "" {
		return "", "", fmt.Errorf("%w: %q", ErrNotRepositoryName, fullName)
	}

	return owner, repo, nil
}

func (c *Client) write(ctx context.Context, send func() error) error {
	c.writes.Lock()
	defer c.writes.Unlock()

	if wait := time.Until(c.nextWrite); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()

		select {
		case <-ctx.Done():
			return fmt.Errorf("github: wait to write: %w", ctx.Err())
		case <-timer.C:
		}
	}

	defer func() { c.nextWrite = time.Now().Add(c.writePause) }()

	return send()
}
