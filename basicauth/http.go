package basicauth

import (
	"net/http"

	"go.laravel.com/web"
)

// HTTP requires Basic Auth on every request the kernel routes.
type HTTP struct{}

// Handle rejects a request that lacks valid Basic Auth and, on success, issues
// the signed cookie Reverb later accepts.
func (HTTP) Handle(r *web.Request, next web.Next) *web.Response {
	creds := credentials(r)
	if !creds.Enabled() {
		return next(r)
	}

	username, password, ok := r.BasicAuth()
	if !ok || !creds.accepts(username, password) {
		return unauthorized()
	}

	res := next(r)

	c, err := issueCookie(r, creds)
	if err != nil {
		return web.Fail(err)
	}

	return res.WithCookie(c)
}

func unauthorized() *web.Response {
	return web.Abort(http.StatusUnauthorized).
		WithHeader("WWW-Authenticate", `Basic realm="Gitaway"`)
}
