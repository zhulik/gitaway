package services

import (
	"context"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/github"
	"app/oidcauth"
)

// ReverbConfig holds the public Reverb client settings shared with the browser
// at runtime so prebuilt images do not depend on Vite build-time env vars.
type ReverbConfig struct {
	Key    string `json:"key"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Scheme string `json:"scheme"`
}

// Services holds app clients and runtime config (GitHub, Basic Auth, OIDC, Reverb).
// Updated as part of PLAN-0005.
type Services struct {
	GitHub            *github.Client
	BasicAuthUsername string
	BasicAuthPassword string
	OIDC              oidcauth.Config
	Reverb            *ReverbConfig
}

// New builds the application services from the environment.
func New(env *config.Env, app *laravel.App) Services {
	return Services{
		GitHub:            github.NewClient(env.String("GITHUB_TOKEN")),
		BasicAuthUsername: strings.TrimSpace(env.String("BASIC_AUTH_USERNAME")),
		BasicAuthPassword: strings.TrimSpace(env.String("BASIC_AUTH_PASSWORD")),
		OIDC:              oidcauth.Load(env),
		Reverb:            loadReverb(env),
	}
}

func loadReverb(env *config.Env) *ReverbConfig {
	if strings.TrimSpace(env.String("BROADCAST_CONNECTION")) != "reverb" {
		return nil
	}

	key := firstNonEmpty(env.String("VITE_REVERB_APP_KEY"), env.String("REVERB_APP_KEY"))
	if key == "" {
		return nil
	}

	scheme := firstNonEmpty(env.String("VITE_REVERB_SCHEME"), env.String("REVERB_SCHEME"), "https")
	host := firstNonEmpty(env.String("VITE_REVERB_HOST"), env.String("REVERB_HOST"))

	port := 443
	if scheme == "http" {
		port = 80
	}

	if raw := firstNonEmpty(env.String("VITE_REVERB_PORT"), env.String("REVERB_PORT")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err == nil && parsed > 0 {
			port = parsed
		}
	}

	return &ReverbConfig{
		Key:    key,
		Host:   host,
		Port:   port,
		Scheme: scheme,
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}

	return ""
}

// From returns the services stored on the current request or job context.
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
