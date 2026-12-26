package oidcauth

import (
	"net/http"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"
)

// IsAuthPath reports whether the path belongs to OIDC authentication routes, implemented as part of PLAN-0005.
func IsAuthPath(path string) bool {
	return path == "/auth/oidc/redirect" ||
		path == "/auth/oidc/callback" ||
		path == "/auth/oidc/logout" ||
		path == "/auth/oidc/logged-out"
}

// Web requires OIDC authentication on web routes, implemented as part of PLAN-0005.
type Web struct {
	Config Config
}

// Handle protects web routes, implemented as part of PLAN-0005.
func (mw Web) Handle(r *web.Request, next web.Next) *web.Response {
	if !mw.Config.Enabled() {
		return next(r)
	}

	path := r.URL.Path
	if IsAuthPath(path) {
		return next(r)
	}

	if cookieValid(r) {
		return next(r)
	}

	if r.ExpectsJSON() {
		return web.Abort(http.StatusUnauthorized)
	}

	if r.Method == http.MethodGet {
		uri := r.URL.RequestURI()
		if uri != "" && uri != "/" {
			r.Session().Put("oidc_intended", uri)
		} else {
			r.Session().Forget("oidc_intended")
		}
	}

	return web.Redirect("/auth/oidc/redirect")
}

// API requires OIDC authentication on API routes, implemented as part of PLAN-0005.
type API struct {
	Config Config
}

// Handle protects API routes, implemented as part of PLAN-0005.
func (mw API) Handle(r *web.Request, next web.Next) *web.Response {
	if !mw.Config.Enabled() {
		return next(r)
	}

	if cookieValid(r) {
		return next(r)
	}

	return web.Abort(http.StatusUnauthorized)
}

// Reverb requires OIDC authentication on Reverb websocket upgrades, implemented as part of PLAN-0005.
type Reverb struct {
	Config Config
}

// Handle protects Reverb upgrades, implemented as part of PLAN-0005.
func (mw Reverb) Handle(r *web.Request, next web.Next) *web.Response {
	if !mw.Config.Enabled() {
		return next(r)
	}

	if skipReverb(r.URL.Path, config.From(r).Reverb.Path) {
		return next(r)
	}

	if cookieValid(r) {
		return next(r)
	}

	return web.Abort(http.StatusUnauthorized)
}

func skipReverb(path, prefix string) bool {
	prefix = strings.Trim(prefix, "/")
	if prefix != "" {
		prefix = "/" + prefix
	}

	if path == prefix+"/up" {
		return true
	}

	apps := prefix + "/apps"

	return path == apps || strings.HasPrefix(path, apps+"/")
}
