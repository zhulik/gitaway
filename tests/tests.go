package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

// New returns a test client for the application, with a private migrated
// database and a testing environment. Extra options override those defaults.
// Isolation comes from that private database, as implemented in PLAN-0004.
func New(tb testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	tb.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"FEATURE_STORE":        "memory",
			"BASIC_AUTH_PASSWORD":  "",
			"BASIC_AUTH_USERNAME":  "",
			"GITHUB_TOKEN":         "",
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       "memory",
			"SMS_SENDER":           "log",
			"WORKFLOW_STORE":       "memory",
			"DATABASE_URL":         privateDatabase(tb),
			"DB_MAX_CONNECTIONS":   "2",
		}),
	}, with...)

	return laraveltest.New(tb, bootstrap.Options(), with...)
}
