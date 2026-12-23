package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
)

// User is the authenticatable account stored for Laravel's session guard.
type User struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        string     `json:"-"`
	RememberToken   *string    `json:"-"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

var _ auth.Authenticatable = User{}

// AuthIdentifier returns the user's ID as the session identifier.
func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

// AuthPassword returns the hashed password used by the session guard.
func (u User) AuthPassword() string {
	return u.Password
}

// AuthRememberToken returns the remember-me token, or an empty string when
// none is stored.
func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

// CurrentUser returns the user on the current session, or nil when nobody is
// authenticated.
func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
