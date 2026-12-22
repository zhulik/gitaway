package services

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/github"
)

type Services struct {
	GitHub            *github.Client
	BasicAuthUsername string
	BasicAuthPassword string
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		GitHub:            github.NewClient(env.String("GITHUB_TOKEN")),
		BasicAuthUsername: strings.TrimSpace(env.String("BASIC_AUTH_USERNAME")),
		BasicAuthPassword: strings.TrimSpace(env.String("BASIC_AUTH_PASSWORD")),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
