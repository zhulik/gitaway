package services

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/github"
	"app/oidcauth"
)

// Services holds the GitHub client, optional Basic Auth credentials, and OIDC config, implemented as part of PLAN-0005.
type Services struct {
	GitHub            *github.Client
	BasicAuthUsername string
	BasicAuthPassword string
	OIDC              oidcauth.Config
}

// New builds the application services from the environment.
func New(env *config.Env, app *laravel.App) Services {
	return Services{
		GitHub:            github.NewClient(env.String("GITHUB_TOKEN")),
		BasicAuthUsername: strings.TrimSpace(env.String("BASIC_AUTH_USERNAME")),
		BasicAuthPassword: strings.TrimSpace(env.String("BASIC_AUTH_PASSWORD")),
		OIDC:              oidcauth.Load(env),
	}
}

// From returns the services stored on the current request or job context.
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
