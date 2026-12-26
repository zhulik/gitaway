package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestTrustedProxiesEnvControlsForwardedProto(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name           string
		trustedProxies string
		wantLocation   string
	}{
		{
			name:           "unconfigured ignores forwarded proto",
			trustedProxies: "",
			wantLocation:   "http://example.com/",
		},
		{
			name:           "wildcard trusts calling proxy",
			trustedProxies: "*",
			wantLocation:   "https://example.com/",
		},
		{
			name:           "comma-separated list with whitespace trusts matching range",
			trustedProxies: " 10.0.0.0/8 , 192.0.2.0/24 ",
			wantLocation:   "https://example.com/",
		},
		{
			name:           "non-matching range ignores forwarded proto",
			trustedProxies: "10.0.0.0/8",
			wantLocation:   "http://example.com/",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			client := tests.New(t, laraveltest.Env(map[string]string{
				"TRUSTED_PROXIES": testCase.trustedProxies,
			}))

			res := client.
				WithoutRedirects().
				WithHeader("X-Forwarded-Proto", "https").
				Post("/notifications/sync", nil)

			res.AssertRedirect(testCase.wantLocation)
		})
	}
}
