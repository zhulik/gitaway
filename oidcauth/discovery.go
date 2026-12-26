package oidcauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const discoveryTimeout = 10 * time.Second

var (
	// ErrDiscoveryStatus means the OIDC discovery endpoint returned a non-200 status (PLAN-0005).
	ErrDiscoveryStatus = errors.New("OIDC discovery returned unexpected status")
	// ErrDiscoveryIncomplete means required endpoints were missing from the discovery document (PLAN-0005).
	ErrDiscoveryIncomplete = errors.New("OIDC discovery document missing required endpoints")
)

// Endpoints holds resolved OIDC provider endpoints, implemented as part of PLAN-0005.
type Endpoints struct {
	AuthorizeURL string
	TokenURL     string
	UserInfoURL  string
}

// ResolveEndpoints returns explicit endpoints when set, or fetches them via discovery (PLAN-0005).
func ResolveEndpoints(ctx context.Context, cfg Config) (Endpoints, error) {
	if cfg.AuthorizeURL != "" && cfg.TokenURL != "" && cfg.UserInfoURL != "" {
		return Endpoints{
			AuthorizeURL: cfg.AuthorizeURL,
			TokenURL:     cfg.TokenURL,
			UserInfoURL:  cfg.UserInfoURL,
		}, nil
	}

	issuer := strings.TrimRight(cfg.IssuerURL, "/")
	discoveryURL := issuer + "/.well-known/openid-configuration"

	client := &http.Client{Timeout: discoveryTimeout}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discoveryURL, http.NoBody)
	if err != nil {
		return Endpoints{}, fmt.Errorf("create OIDC discovery request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return Endpoints{}, fmt.Errorf("fetch OIDC discovery document: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return Endpoints{}, fmt.Errorf("%w: %d", ErrDiscoveryStatus, resp.StatusCode)
	}

	var doc struct {
		AuthorizeURL string `json:"authorization_endpoint"` //nolint:tagliatelle // OIDC spec field name
		TokenURL     string `json:"token_endpoint"`         //nolint:tagliatelle // OIDC spec field name
		UserInfoURL  string `json:"userinfo_endpoint"`      //nolint:tagliatelle // OIDC spec field name
	}

	err = json.NewDecoder(resp.Body).Decode(&doc)
	if err != nil {
		return Endpoints{}, fmt.Errorf("decode OIDC discovery document: %w", err)
	}

	if doc.AuthorizeURL == "" || doc.TokenURL == "" || doc.UserInfoURL == "" {
		return Endpoints{}, fmt.Errorf(
			"%w (auth=%q, token=%q, userinfo=%q)",
			ErrDiscoveryIncomplete,
			doc.AuthorizeURL,
			doc.TokenURL,
			doc.UserInfoURL,
		)
	}

	return Endpoints{
		AuthorizeURL: doc.AuthorizeURL,
		TokenURL:     doc.TokenURL,
		UserInfoURL:  doc.UserInfoURL,
	}, nil
}
