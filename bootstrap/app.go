package bootstrap

import (
	"context"
	"fmt"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/basicauth"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/metrics"
	"app/models"
	"app/oidcauth"
	"app/resources"
	"app/routes"
	"app/services"
	"app/workflows" // PLAN-0006
)

// Options returns the application configuration Laravel runs with.
// Updated as part of PLAN-0005 to register optional OIDC auth.
func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Register: register,
		Middleware: func(stack *laravel.Middleware, _ *config.Config) {
			// gitaway_oidc is HMAC-signed by oidcauth and must stay unencrypted so
			// API and Reverb middleware can verify it outside the web group (PLAN-0005).
			stack.Replace(middleware.EncryptCookies{Except: []string{"gitaway_oidc"}})
			stack.Web.Append(auth.Session[models.User]{})

			stack.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,
		Workflows: workflows.All, // PLAN-0006

		Services: laravel.BuildServices(services.New),
	}
}

const (
	metricsFlushEvery       = 24 * time.Hour
	unreadGaugeRefreshEvery = time.Minute
)

func register(app *laravel.Registrar) error {
	registerTrustedProxies(app)

	err := registerAuth(app)
	if err != nil {
		return err
	}

	return registerMetrics(app)
}

func registerTrustedProxies(app *laravel.Registrar) {
	proxies := parseTrustedProxies(app.Env().String("TRUSTED_PROXIES"))
	if len(proxies) == 0 {
		return
	}

	app.Middleware(func(mw *laravel.Middleware) {
		mw.Proxies = proxies
	})
}

func parseTrustedProxies(raw string) []string {
	var proxies []string

	for part := range strings.SplitSeq(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			proxies = append(proxies, trimmed)
		}
	}

	return proxies
}

func registerMetrics(app *laravel.Registrar) error {
	cfg := metrics.Load(app.Env())
	if !cfg.Enabled() {
		return nil
	}

	provider, err := metrics.Start(context.Background(), cfg, app.Config().App.Name)
	if err != nil {
		return fmt.Errorf("start metrics: %w", err)
	}

	httpMetrics, err := metrics.NewHTTP(provider)
	if err != nil {
		return fmt.Errorf("create http metrics middleware: %w", err)
	}

	unreadGauge, err := metrics.RegisterUnreadGauge(provider) // PLAN-0007
	if err != nil {
		return fmt.Errorf("register unread gauge: %w", err) // PLAN-0007
	}

	app.Middleware(func(mw *laravel.Middleware) {
		mw.Global.Append(httpMetrics)
	})

	app.Ticks(
		laravel.Tick{
			Name:        "metrics.unread_gauge",
			Every:       unreadGaugeRefreshEvery,
			Immediately: true,
			Run:         unreadGauge.Refresh,
		},
		laravel.Tick{
			Name:          "metrics.flush",
			Every:         metricsFlushEvery,
			RunOnShutdown: true,
			Run: func(ctx context.Context) error {
				return provider.ForceFlush(ctx)
			},
		},
	)

	return nil
}

func registerAuth(app *laravel.Registrar) error {
	err := basicauth.Check(app.Env())
	if err != nil {
		return fmt.Errorf("check basic auth: %w", err)
	}

	err = oidcauth.Check(app.Env())
	if err != nil {
		return fmt.Errorf("check oidc auth: %w", err)
	}

	basicCreds := basicauth.Load(app.Env())
	oidcCfg := oidcauth.Load(app.Env())

	if basicCreds.Enabled() && oidcCfg.Enabled() {
		return oidcauth.ErrConflictWithBasicAuth
	}

	if basicCreds.Enabled() {
		app.Middleware(func(mw *laravel.Middleware) {
			mw.Global.Append(basicauth.HTTP{})
			mw.Reverb.Append(basicauth.Reverb{})
		})
	}

	if oidcCfg.Enabled() {
		endpoints, err := oidcauth.ResolveEndpoints(context.Background(), oidcCfg)
		if err != nil {
			return fmt.Errorf("resolve oidc endpoints: %w", err)
		}

		app.SocialProvider("oidc", social.OAuth2{
			AuthorizeURL: endpoints.AuthorizeURL,
			TokenURL:     endpoints.TokenURL,
			Scopes:       oidcCfg.Scopes,
			ClientID:     oidcCfg.ClientID,
			ClientSecret: oidcCfg.ClientSecret,
			RedirectURI:  oidcCfg.RedirectURI,
			User:         social.UserInfo(endpoints.UserInfoURL),
		})

		app.Middleware(func(mw *laravel.Middleware) {
			mw.Web.Append(oidcauth.Web{Config: oidcCfg})
			mw.API.Append(oidcauth.API{Config: oidcCfg})
			mw.Reverb.Append(oidcauth.Reverb{Config: oidcCfg})
		})
	}

	return nil
}

func share(r *web.Request) (inertia.Props, error) {
	svc := services.From(r)

	return inertia.Props{
		"name":        config.From(r).App.Name,
		"status":      r.Session().Get("status"),
		"oidcEnabled": svc.OIDC.Enabled(),
		"reverb":      svc.Reverb,
	}, nil
}
