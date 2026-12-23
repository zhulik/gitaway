package basicauth

import (
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"
)

// Reverb allows a WebSocket upgrade when the signed cookie or Basic Auth is present.
type Reverb struct{}

// Handle allows the upgrade when the signed cookie or Basic Auth is present.
func (Reverb) Handle(r *web.Request, next web.Next) *web.Response {
	creds := credentials(r)
	if !creds.Enabled() {
		return next(r)
	}

	if skipReverb(r.URL.Path, config.From(r).Reverb.Path) {
		return next(r)
	}

	if cookieValid(r, creds) {
		return next(r)
	}

	username, password, ok := r.BasicAuth()
	if ok && creds.accepts(username, password) {
		return next(r)
	}

	return unauthorized()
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
