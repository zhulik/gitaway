package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestReverbConfigSharedPropIsNilWhenNotUsingReverb(t *testing.T) {
	t.Parallel()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"BROADCAST_CONNECTION": "discard",
		"REVERB_APP_KEY":       "should-not-leak",
	}))

	client.Get("/settings").
		AssertOK().
		AssertProp("reverb", nil)
}

func TestReverbConfigSharedPropReadsReverbEnvAtRuntime(t *testing.T) {
	t.Parallel()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"BROADCAST_CONNECTION": "reverb",
		"REVERB_APP_ID":        "gitaway",
		"REVERB_APP_KEY":       "public-key",
		"REVERB_APP_SECRET":    "super-secret",
		"REVERB_HOST":          "reverb.local",
		"REVERB_PORT":          "8080",
		"REVERB_SCHEME":        "http",
		"VITE_REVERB_APP_KEY":  "",
		"VITE_REVERB_HOST":     "",
		"VITE_REVERB_PORT":     "",
		"VITE_REVERB_SCHEME":   "",
	}))

	client.Get("/settings").
		AssertOK().
		AssertProp("reverb.key", "public-key").
		AssertProp("reverb.host", "reverb.local").
		AssertProp("reverb.port", float64(8080)).
		AssertProp("reverb.scheme", "http").
		AssertPropMissing("reverb.secret")
}

func TestReverbConfigSharedPropPrefersViteReverbOverrides(t *testing.T) {
	t.Parallel()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"BROADCAST_CONNECTION": "reverb",
		"REVERB_APP_ID":        "gitaway",
		"REVERB_APP_KEY":       "internal-key",
		"REVERB_APP_SECRET":    "super-secret",
		"REVERB_HOST":          "gitaway-reverb",
		"REVERB_PORT":          "8080",
		"REVERB_SCHEME":        "http",
		"VITE_REVERB_APP_KEY":  "browser-key",
		"VITE_REVERB_HOST":     "gitaway.example.com",
		"VITE_REVERB_PORT":     "443",
		"VITE_REVERB_SCHEME":   "https",
	}))

	client.Get("/settings").
		AssertOK().
		AssertProp("reverb.key", "browser-key").
		AssertProp("reverb.host", "gitaway.example.com").
		AssertProp("reverb.port", float64(443)).
		AssertProp("reverb.scheme", "https")
}
