package feature_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"app/basicauth"
	"app/bootstrap"
	"app/tests"
)

const (
	basicAuthUser     = "gitaway"
	basicAuthPassword = "secret-password"
)

func TestBasicAuthOffLeavesTheAppOpen(t *testing.T) {
	t.Parallel()

	client := tests.New(t)

	client.Get("/").AssertOK()
}

func TestBasicAuthRejectsMissingCredentials(t *testing.T) {
	t.Parallel()

	client := tests.New(t, basicAuthEnv())

	client.Get("/").
		AssertUnauthorized().
		AssertHeader("WWW-Authenticate", `Basic realm="Gitaway"`)

	client.Post("/notifications/sync", nil).
		AssertUnauthorized().
		AssertHeader("WWW-Authenticate", `Basic realm="Gitaway"`)
}

func TestBasicAuthAcceptsCorrectCredentialsAndSetsCookie(t *testing.T) {
	t.Parallel()

	client := tests.New(t, basicAuthEnv())

	res := withBasicAuth(client, basicAuthPassword).Get("/")
	res.AssertOK().AssertCookiePresent("gitaway_basic")

	cookie := res.Cookie("gitaway_basic")
	if cookie == nil {
		t.Fatal("expected gitaway_basic cookie")
	}

	if strings.Contains(cookie.Value, basicAuthPassword) {
		t.Fatal("cookie must not contain the password")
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
}

func TestBasicAuthRejectsWrongPassword(t *testing.T) {
	t.Parallel()

	client := tests.New(t, basicAuthEnv())

	withBasicAuth(client, "wrong").Get("/").
		AssertUnauthorized().
		AssertHeader("WWW-Authenticate", `Basic realm="Gitaway"`)
}

func TestBasicAuthLeavesHealthOpen(t *testing.T) {
	t.Parallel()

	client := tests.New(t, basicAuthEnv())

	client.Get("/up").AssertOK()
}

func TestBasicAuthCookieDoesNotReplaceTheHeader(t *testing.T) {
	t.Parallel()

	client := tests.New(t, basicAuthEnv())

	withBasicAuth(client, basicAuthPassword).Get("/").AssertOK()

	client.Get("/").AssertUnauthorized()
}

func TestBasicAuthProtectsAPIStaticAndUnmatchedPaths(t *testing.T) {
	t.Parallel()

	client := tests.New(t, basicAuthEnv())

	client.GetJSON("/api/version").AssertUnauthorized()
	client.Get("/favicon.ico").AssertUnauthorized()
	client.Get("/missing-page").AssertUnauthorized()

	auth := withBasicAuth(client, basicAuthPassword)
	auth.GetJSON("/api/version").AssertOK()
	auth.Get("/favicon.ico").AssertOK()
}

func TestBasicAuthStartupFailsWhenOnlyOneVariableIsSet(t *testing.T) {
	t.Parallel()

	_, err := laravel.New(startupOptions(t, map[string]string{
		"BASIC_AUTH_USERNAME": basicAuthUser,
	}))
	if err == nil || !strings.Contains(err.Error(), "BASIC_AUTH_PASSWORD") {
		t.Fatalf("got %v, want an error naming BASIC_AUTH_PASSWORD", err)
	}

	_, err = laravel.New(startupOptions(t, map[string]string{
		"BASIC_AUTH_PASSWORD": basicAuthPassword,
	}))
	if err == nil || !strings.Contains(err.Error(), "BASIC_AUTH_USERNAME") {
		t.Fatalf("got %v, want an error naming BASIC_AUTH_USERNAME", err)
	}
}

func TestBasicAuthStartupAllowsBothEmpty(t *testing.T) {
	t.Parallel()

	app, err := laravel.New(startupOptions(t, map[string]string{
		"BASIC_AUTH_USERNAME": "  ",
		"BASIC_AUTH_PASSWORD": "",
	}))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = app.Close() })
}

func TestReverbBasicAuthCookieAndHeader(t *testing.T) {
	t.Parallel()

	client := tests.New(t, basicAuthEnv())
	reverb := reverbKernel(t, client)

	issued := withBasicAuth(client, basicAuthPassword).Get("/").AssertOK()

	cookie := issued.Cookie("gitaway_basic")
	if cookie == nil {
		t.Fatal("expected gitaway_basic cookie")
	}

	assertReverb(t, reverb, "/app/gitaway-local-key", "", nil, http.StatusUnauthorized)
	assertReverb(
		t,
		reverb,
		"/app/gitaway-local-key",
		basicAuthHeader(basicAuthPassword),
		nil,
		http.StatusOK,
	)
	assertReverb(t, reverb, "/app/gitaway-local-key", "", cookie, http.StatusOK)
	assertReverb(t, reverb, "/apps/gitaway/events", "", nil, http.StatusOK)
	assertReverb(t, reverb, "/up", "", nil, http.StatusOK)
}

func TestReverbBasicAuthSkipsPrefixedHealthAndPublishing(t *testing.T) {
	t.Parallel()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"BASIC_AUTH_USERNAME": basicAuthUser,
		"BASIC_AUTH_PASSWORD": basicAuthPassword,
		"REVERB_SERVER_PATH":  "/reverb",
	}))
	reverb := reverbKernel(t, client)

	assertReverb(t, reverb, "/reverb/up", "", nil, http.StatusOK)
	assertReverb(t, reverb, "/reverb/apps/gitaway/events", "", nil, http.StatusOK)
	assertReverb(t, reverb, "/reverb/app/gitaway-local-key", "", nil, http.StatusUnauthorized)
	assertReverb(t, reverb, "/up", "", nil, http.StatusUnauthorized)
}

func basicAuthEnv() laraveltest.Option {
	return laraveltest.Env(map[string]string{
		"BASIC_AUTH_USERNAME": basicAuthUser,
		"BASIC_AUTH_PASSWORD": basicAuthPassword,
	})
}

func withBasicAuth(client *laraveltest.Client, password string) *laraveltest.Client {
	return client.WithHeader("Authorization", basicAuthHeader(password))
}

func basicAuthHeader(password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(basicAuthUser+":"+password))
}

func startupOptions(t *testing.T, env map[string]string) laravel.Options {
	t.Helper()

	options := bootstrap.Options()
	cfg := laraveltest.Config()
	cfg.Database.URL = tests.DatabaseURL(t)
	cfg.Database.MaxConnections = 2
	options.Config = cfg
	options.Env = config.NewEnv(env)

	return options
}

func reverbKernel(t *testing.T, client *laraveltest.Client) http.Handler {
	t.Helper()

	return &web.Kernel{
		Config: config.From(client.Context()),
		Handler: web.Handler(func(r *web.Request) *web.Response {
			return basicauth.Reverb{}.Handle(r, func(*web.Request) *web.Response {
				return web.Text("ok")
			})
		}),
		Scope: func(r *web.Request) context.Context {
			return client.Context()
		},
	}
}

func assertReverb(t *testing.T, handler http.Handler, path, authorization string, cookie *http.Cookie, want int) {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}

	if cookie != nil {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != want {
		t.Errorf("%s: status %d, want %d", path, rec.Code, want)
	}
}
