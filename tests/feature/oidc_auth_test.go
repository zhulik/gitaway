package feature_test

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"app/bootstrap"
	"app/oidcauth"
	"app/tests"
)

const (
	oidcIssuer       = "https://auth.example.com"
	oidcClientID     = "test-client-id"
	oidcClientSecret = "test-client-secret"
)

func TestOIDCAuthOffLeavesTheAppOpen(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Get("/").AssertOK()
	client.Get("/auth/oidc/redirect").AssertNotFound()
}

func TestOIDCAuthStartupFailsWhenPartialConfig(t *testing.T) {
	t.Parallel()

	_, err := laravel.New(startupOptionsOIDC(t, map[string]string{
		"OIDC_ISSUER_URL": oidcIssuer,
	}))
	if err == nil || !strings.Contains(err.Error(), "OIDC_CLIENT_ID") {
		t.Fatalf("got %v, want error naming OIDC_CLIENT_ID", err)
	}

	_, err = laravel.New(startupOptionsOIDC(t, map[string]string{
		"OIDC_CLIENT_ID": oidcClientID,
	}))
	if err == nil || !strings.Contains(err.Error(), "OIDC_ISSUER_URL") {
		t.Fatalf("got %v, want error naming OIDC_ISSUER_URL", err)
	}
}

func TestOIDCAuthStartupFailsWhenConflictingWithBasicAuth(t *testing.T) {
	t.Parallel()

	_, err := laravel.New(startupOptionsOIDC(t, map[string]string{
		"OIDC_ISSUER_URL":     oidcIssuer,
		"OIDC_CLIENT_ID":      oidcClientID,
		"OIDC_CLIENT_SECRET":  oidcClientSecret,
		"BASIC_AUTH_USERNAME": "gitaway",
		"BASIC_AUTH_PASSWORD": "secret",
	}))
	if err == nil || !strings.Contains(err.Error(), "cannot enable both basic auth and OIDC auth") {
		t.Fatalf("got %v, want conflict error", err)
	}
}

func TestOIDCAuthRedirectsGuestsAndPreservesIntended(t *testing.T) {
	t.Parallel()

	client := tests.New(t, oidcEnv())

	client.Get("/settings").AssertRedirect("/auth/oidc/redirect")
	client.GetJSON("/api/version").AssertUnauthorized()
	client.Get("/up").AssertOK()
}

func TestOIDCAuthFullLoginAndLogoutFlow(t *testing.T) {
	t.Parallel()

	client := tests.New(t, oidcEnv())
	oidc := client.FakeSocial("oidc", &social.Profile{
		ID:            "user-123",
		Name:          "Test User",
		Email:         "test@example.com",
		EmailVerified: true,
	})

	loc := client.Get("/settings").AssertRedirect("/auth/oidc/redirect").Header.Get("Location")
	parsed, _ := url.Parse(loc)
	state := parsed.Query().Get("state")

	cbRes := oidc.Get("/auth/oidc/callback?state=" + state + "&code=code").AssertRedirect("/settings")
	cbRes.AssertCookiePresent("gitaway_oidc")

	cookie := cbRes.Cookie("gitaway_oidc")
	if cookie == nil {
		t.Fatal("expected gitaway_oidc cookie")
	}

	if cookie.Path != "/" {
		t.Errorf("cookie path = %q, want /", cookie.Path)
	}

	if cookie.Domain != "" {
		t.Errorf("cookie domain = %q, want host-only", cookie.Domain)
	}

	if !cookie.HttpOnly {
		t.Error("cookie should be HttpOnly")
	}

	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie SameSite = %v, want Lax", cookie.SameSite)
	}

	client.Get("/settings").AssertOK()
	client.GetJSON("/api/version").AssertOK()

	client.Post("/auth/oidc/logout", nil).AssertRedirect("/auth/oidc/logged-out")
	client.Get("/auth/oidc/logged-out").AssertOK()

	client.Get("/settings").AssertRedirect("/auth/oidc/redirect")
}

func TestOIDCAuthUserCancellationReturnsForbidden(t *testing.T) {
	t.Parallel()

	client := tests.New(t, oidcEnv())
	client.FakeSocialDenied("oidc")

	client.Get("/auth/oidc/callback").AssertForbidden()
}

func TestOIDCAuthAllowlists(t *testing.T) {
	t.Parallel()

	clientEmails := tests.New(t, oidcEnvWith(map[string]string{
		"OIDC_ALLOWED_EMAILS": "allowed@example.com, other@example.com",
	}))

	unverified := clientEmails.FakeSocial("oidc", &social.Profile{
		ID:            "u-1",
		Email:         "unverified@example.com",
		EmailVerified: false,
	})
	unverified.Get("/auth/oidc/redirect")
	unverified.Get("/auth/oidc/callback").AssertForbidden()

	stranger := clientEmails.FakeSocial("oidc", &social.Profile{
		ID:            "u-2",
		Email:         "stranger@example.com",
		EmailVerified: true,
	})
	stranger.Get("/auth/oidc/redirect")
	stranger.Get("/auth/oidc/callback").AssertForbidden()

	allowed := clientEmails.FakeSocial("oidc", &social.Profile{
		ID:            "u-3",
		Email:         "allowed@example.com",
		EmailVerified: true,
	})
	allowed.Get("/auth/oidc/redirect")
	allowed.Get("/auth/oidc/callback").AssertRedirect("/")

	clientGroups := tests.New(t, oidcEnvWith(map[string]string{
		"OIDC_ALLOWED_GROUPS": "admin,dev",
	}))

	viewer := clientGroups.FakeSocial("oidc", &social.Profile{
		ID:    "g-1",
		Email: "user@example.com",
		Raw:   map[string]any{"groups": []any{"viewer"}},
	})
	viewer.Get("/auth/oidc/redirect")
	viewer.Get("/auth/oidc/callback").AssertForbidden()

	dev := clientGroups.FakeSocial("oidc", &social.Profile{
		ID:    "g-2",
		Email: "user@example.com",
		Raw:   map[string]any{"groups": []any{"dev"}},
	})
	dev.Get("/auth/oidc/redirect")
	dev.Get("/auth/oidc/callback").AssertRedirect("/")
}

func TestOIDCDiscoveryFetching(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/.well-known/openid-configuration" {
			_, _ = writer.Write([]byte(`{
				"authorization_endpoint": "https://auth.example.com/authorize",
				"token_endpoint": "https://auth.example.com/token",
				"userinfo_endpoint": "https://auth.example.com/userinfo"
			}`))

			return
		}

		writer.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	client := tests.New(t, laraveltest.Env(map[string]string{
		"OIDC_ISSUER_URL":    srv.URL,
		"OIDC_CLIENT_ID":     oidcClientID,
		"OIDC_CLIENT_SECRET": oidcClientSecret,
	}))

	client.Get("/up").AssertOK()
}

func TestReverbOIDCAuth(t *testing.T) {
	t.Parallel()

	client := tests.New(t, oidcEnv())
	reverb := reverbKernelOIDC(t, client)

	oidc := client.FakeSocial("oidc", &social.Profile{
		ID:    "u-rev",
		Email: "rev@example.com",
	})
	oidc.Get("/auth/oidc/redirect").AssertRedirect("https://social.fake/oidc/authorize")
	cbRes := oidc.Get("/auth/oidc/callback").AssertRedirect("/")

	cookie := cbRes.Cookie("gitaway_oidc")
	if cookie == nil {
		t.Fatal("expected gitaway_oidc cookie")
	}

	client.Get("/settings").AssertOK()

	assertReverb(t, reverb, "/app/gitaway-local-key", "", nil, http.StatusUnauthorized)
	assertReverb(t, reverb, "/app/gitaway-local-key", "", cookie, http.StatusOK)
	assertReverb(t, reverb, "/apps/gitaway/events", "", nil, http.StatusOK)
	assertReverb(t, reverb, "/up", "", nil, http.StatusOK)
}

func oidcEnvMap() map[string]string {
	//nolint:gosec // G101 false positive on test OIDC env variable names
	return map[string]string{
		"OIDC_ISSUER_URL":    oidcIssuer,
		"OIDC_CLIENT_ID":     oidcClientID,
		"OIDC_CLIENT_SECRET": oidcClientSecret,
		"OIDC_AUTHORIZE_URL": "https://auth.example.com/auth",
		"OIDC_TOKEN_URL":     "https://auth.example.com/token",
		"OIDC_USERINFO_URL":  "https://auth.example.com/userinfo",
	}
}

func oidcEnv() laraveltest.Option {
	return laraveltest.Env(oidcEnvMap())
}

func oidcEnvWith(extra map[string]string) laraveltest.Option {
	env := oidcEnvMap()
	maps.Copy(env, extra)

	return laraveltest.Env(env)
}

func startupOptionsOIDC(t *testing.T, env map[string]string) laravel.Options {
	t.Helper()

	options := bootstrap.Options()
	cfg := laraveltest.Config()
	cfg.Database.URL = tests.DatabaseURL(t)
	cfg.Database.MaxConnections = 2
	options.Config = cfg
	options.Env = config.NewEnv(env)

	return options
}

func reverbKernelOIDC(t *testing.T, client *laraveltest.Client) http.Handler {
	t.Helper()

	cfg := oidcauth.Load(config.NewEnv(oidcEnvMap()))

	return &web.Kernel{
		Config: config.From(client.Context()),
		Handler: web.Handler(func(r *web.Request) *web.Response {
			return oidcauth.Reverb{Config: cfg}.Handle(r, func(*web.Request) *web.Response {
				return web.Text("ok")
			})
		}),
		Scope: func(r *web.Request) context.Context {
			return client.Context()
		},
	}
}
