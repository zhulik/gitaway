package services

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/github"
)

// Services holds the GitHub client and the optional Basic Auth credentials.
type Services struct {
	GitHub            *github.Client
	BasicAuthUsername string
	BasicAuthPassword string
}

// New builds the application services from the environment.
func New(env *config.Env, app *laravel.App) Services {
	return Services{
		GitHub:            github.NewClient(env.String("GITHUB_TOKEN")),
		BasicAuthUsername: strings.TrimSpace(env.String("BASIC_AUTH_USERNAME")),
		BasicAuthPassword: strings.TrimSpace(env.String("BASIC_AUTH_PASSWORD")),
	}
}

// From returns the services stored on the current request or job context.
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
