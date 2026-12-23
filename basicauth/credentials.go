package basicauth

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"

	"app/services"
)

// ErrUsernameNotSet means BASIC_AUTH_PASSWORD is set and BASIC_AUTH_USERNAME is empty.
var ErrUsernameNotSet = errors.New("BASIC_AUTH_USERNAME is not set")

// ErrPasswordNotSet means BASIC_AUTH_USERNAME is set and BASIC_AUTH_PASSWORD is empty.
var ErrPasswordNotSet = errors.New("BASIC_AUTH_PASSWORD is not set")

// Credentials are the optional HTTP Basic Auth username and password.
type Credentials struct {
	Username string
	Password string
}

// Load reads BASIC_AUTH_USERNAME and BASIC_AUTH_PASSWORD. Whitespace-only
// values count as empty.
func Load(env *config.Env) Credentials {
	return Credentials{
		Username: strings.TrimSpace(env.String("BASIC_AUTH_USERNAME")),
		Password: strings.TrimSpace(env.String("BASIC_AUTH_PASSWORD")),
	}
}

// Enabled reports whether both credentials are set.
func (c Credentials) Enabled() bool {
	return c.Username != "" && c.Password != ""
}

// Check refuses to start when only one of the two variables is set.
func Check(env *config.Env) error {
	creds := Load(env)
	if creds.Username == "" && creds.Password != "" {
		return ErrUsernameNotSet
	}

	if creds.Password == "" && creds.Username != "" {
		return ErrPasswordNotSet
	}

	return nil
}

func credentials(r *web.Request) Credentials {
	s := services.From(r)

	return Credentials{
		Username: s.BasicAuthUsername,
		Password: s.BasicAuthPassword,
	}
}

func (c Credentials) accepts(username, password string) bool {
	userOK := equal(username, c.Username)
	passOK := equal(password, c.Password)

	return userOK && passOK
}

func equal(got, want string) bool {
	gotSum := sha256.Sum256([]byte(got))
	wantSum := sha256.Sum256([]byte(want))

	return subtle.ConstantTimeCompare(gotSum[:], wantSum[:]) == 1
}
