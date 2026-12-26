package oidcauth

import (
	"errors"
	"slices"
	"strings"

	"go.laravel.com/auth/social"
	"go.laravel.com/config"
)

var (
	// ErrIssuerNotSet means client credentials are set while OIDC_ISSUER_URL is empty (PLAN-0005).
	ErrIssuerNotSet = errors.New("OIDC_ISSUER_URL is not set")
	// ErrClientIDNotSet means OIDC_ISSUER_URL is set while OIDC_CLIENT_ID is empty (PLAN-0005).
	ErrClientIDNotSet = errors.New("OIDC_CLIENT_ID is not set")
	// ErrClientSecretNotSet means OIDC_ISSUER_URL is set while OIDC_CLIENT_SECRET is empty (PLAN-0005).
	ErrClientSecretNotSet = errors.New("OIDC_CLIENT_SECRET is not set")
	// ErrConflictWithBasicAuth means both basic auth and OIDC auth are enabled (PLAN-0005).
	ErrConflictWithBasicAuth = errors.New("cannot enable both basic auth and OIDC auth")
)

// Config holds OIDC authentication settings loaded from the environment, implemented as part of PLAN-0005.
type Config struct {
	IssuerURL     string
	ClientID      string
	ClientSecret  string
	RedirectURI   string
	Scopes        []string
	AllowedEmails []string
	AllowedGroups []string
	AuthorizeURL  string
	TokenURL      string
	UserInfoURL   string
}

// Load reads OIDC configuration variables from env, implemented as part of PLAN-0005.
func Load(env *config.Env) Config {
	issuer := strings.TrimSpace(env.String("OIDC_ISSUER_URL"))
	clientID := strings.TrimSpace(env.String("OIDC_CLIENT_ID"))
	clientSecret := strings.TrimSpace(env.String("OIDC_CLIENT_SECRET"))
	redirectURI := strings.TrimSpace(env.String("OIDC_REDIRECT_URI"))

	scopes := parseScopes(env.String("OIDC_SCOPES"))
	allowedEmails := parseLowerList(env.String("OIDC_ALLOWED_EMAILS"), ",")
	allowedGroups := parseList(env.String("OIDC_ALLOWED_GROUPS"), ",")

	if len(allowedGroups) > 0 && !slices.Contains(scopes, "groups") {
		scopes = append(scopes, "groups")
	}

	return Config{
		IssuerURL:     issuer,
		ClientID:      clientID,
		ClientSecret:  clientSecret,
		RedirectURI:   redirectURI,
		Scopes:        scopes,
		AllowedEmails: allowedEmails,
		AllowedGroups: allowedGroups,
		AuthorizeURL:  strings.TrimSpace(env.String("OIDC_AUTHORIZE_URL")),
		TokenURL:      strings.TrimSpace(env.String("OIDC_TOKEN_URL")),
		UserInfoURL:   strings.TrimSpace(env.String("OIDC_USERINFO_URL")),
	}
}

// Enabled reports whether OIDC authentication is configured, implemented as part of PLAN-0005.
func (c Config) Enabled() bool {
	return c.IssuerURL != "" && c.ClientID != "" && c.ClientSecret != ""
}

// Check validates OIDC configuration consistency, implemented as part of PLAN-0005.
func Check(env *config.Env) error {
	issuer := strings.TrimSpace(env.String("OIDC_ISSUER_URL"))
	clientID := strings.TrimSpace(env.String("OIDC_CLIENT_ID"))
	clientSecret := strings.TrimSpace(env.String("OIDC_CLIENT_SECRET"))

	hasAny := issuer != "" || clientID != "" || clientSecret != ""
	if !hasAny {
		return nil
	}

	if issuer == "" {
		return ErrIssuerNotSet
	}

	if clientID == "" {
		return ErrClientIDNotSet
	}

	if clientSecret == "" {
		return ErrClientSecretNotSet
	}

	return nil
}

// Allows checks whether profile satisfies configured email and group allowlists (PLAN-0005).
func (c Config) Allows(profile *social.Profile) bool {
	if len(c.AllowedEmails) > 0 {
		if !profile.EmailVerified {
			return false
		}

		email := strings.ToLower(strings.TrimSpace(profile.Email))
		if !slices.Contains(c.AllowedEmails, email) {
			return false
		}
	}

	if len(c.AllowedGroups) > 0 {
		userGroups := extractGroups(profile.Raw)
		if !hasAnyGroup(userGroups, c.AllowedGroups) {
			return false
		}
	}

	return true
}

func hasAnyGroup(userGroups, allowed []string) bool {
	for _, group := range userGroups {
		if slices.Contains(allowed, group) {
			return true
		}
	}

	return false
}

func parseScopes(raw string) []string {
	scopesRaw := strings.TrimSpace(raw)
	if scopesRaw == "" {
		return []string{"openid", "profile", "email"}
	}

	scopes := parseList(scopesRaw, ",")
	if len(scopes) == 1 {
		scopes = parseList(scopesRaw, " ")
	}

	return scopes
}

func parseList(raw, sep string) []string {
	if raw == "" {
		return nil
	}

	var out []string

	for part := range strings.SplitSeq(raw, sep) {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}

	return out
}

func parseLowerList(raw, sep string) []string {
	parts := parseList(raw, sep)
	if len(parts) == 0 {
		return nil
	}

	out := make([]string, 0, len(parts))

	for _, part := range parts {
		out = append(out, strings.ToLower(part))
	}

	return out
}

func extractGroups(raw map[string]any) []string {
	if raw == nil {
		return nil
	}

	val, ok := raw["groups"]
	if !ok {
		return nil
	}

	switch groups := val.(type) {
	case []string:
		out := make([]string, 0, len(groups))

		for _, group := range groups {
			if group = strings.TrimSpace(group); group != "" {
				out = append(out, group)
			}
		}

		return out
	case []any:
		out := make([]string, 0, len(groups))

		for _, item := range groups {
			if s, ok := item.(string); ok {
				if s = strings.TrimSpace(s); s != "" {
					out = append(out, s)
				}
			}
		}

		return out
	case string:
		return parseList(groups, ",")
	}

	return nil
}
