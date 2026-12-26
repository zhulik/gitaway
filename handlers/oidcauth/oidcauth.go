package oidcauth

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/auth/social"
	"go.laravel.com/web"

	"app/oidcauth"
	"app/services"
)

const loggedOutHTML = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="utf-8">
    <title>Signed Out - Gitaway</title>
    <style>
        body {
            font-family: ui-sans-serif, system-ui, sans-serif;
            background: #f4f4f5;
            color: #18181b;
            display: flex;
            align-items: center;
            justify-content: center;
            height: 100vh;
            margin: 0;
        }
        .card {
            background: white;
            padding: 2rem;
            border-radius: 0.5rem;
            box-shadow: 0 1px 3px rgba(0, 0, 0, 0.1);
            text-align: center;
            max-width: 24rem;
            width: 100%;
        }
        h1 { font-size: 1.25rem; font-weight: 600; margin-bottom: 0.75rem; }
        p { color: #71717a; font-size: 0.875rem; margin-bottom: 1.5rem; }
        a {
            display: inline-block;
            background: #18181b;
            color: white;
            padding: 0.5rem 1rem;
            border-radius: 0.375rem;
            text-decoration: none;
            font-size: 0.875rem;
            font-weight: 500;
        }
        a:hover { background: #27272a; }
    </style>
</head>
<body>
    <div class="card">
        <h1>You have been signed out</h1>
        <p>Your session has ended securely.</p>
        <a href="/auth/oidc/redirect">Sign in again</a>
    </div>
</body>
</html>`

// Redirect redirects the user to the OIDC provider, implemented as part of PLAN-0005.
func Redirect(r *web.Request) *web.Response {
	svc := services.From(r)
	if !svc.OIDC.Enabled() {
		return web.Abort(http.StatusNotFound)
	}

	if intended := r.URL.Query().Get("intended"); intended != "" {
		if strings.HasPrefix(intended, "/") && !strings.HasPrefix(intended, "//") {
			r.Session().Put("oidc_intended", intended)
		}
	}

	return social.Redirect(r, "oidc")
}

// Callback handles the OIDC provider callback, implemented as part of PLAN-0005.
func Callback(r *web.Request) *web.Response {
	svc := services.From(r)
	if !svc.OIDC.Enabled() {
		return web.Abort(http.StatusNotFound)
	}

	profile, err := social.User(r, "oidc")
	if errors.Is(err, social.ErrDenied) {
		return web.Abort(http.StatusForbidden)
	}

	if err != nil {
		return web.Fail(err)
	}

	if !svc.OIDC.Allows(profile) {
		return web.Abort(http.StatusForbidden)
	}

	cookie, err := oidcauth.IssueCookie(r, profile.ID, profile.Email, profile.Name)
	if err != nil {
		return web.Fail(err)
	}

	intended := "/"

	if val, ok := r.Session().Value[string]("oidc_intended"); ok && val != "" {
		if strings.HasPrefix(val, "/") && !strings.HasPrefix(val, "//") {
			intended = val
		}

		r.Session().Forget("oidc_intended")
	}

	return web.Redirect(intended).WithCookie(cookie)
}

// Logout clears the OIDC cookie and redirects to the logged-out page, implemented as part of PLAN-0005.
func Logout(r *web.Request) *web.Response {
	svc := services.From(r)
	if !svc.OIDC.Enabled() {
		return web.Abort(http.StatusNotFound)
	}

	cleared := oidcauth.ClearCookie(r)

	return web.Redirect("/auth/oidc/logged-out").WithCookie(cleared)
}

// LoggedOut renders a self-contained HTML page confirming sign out, implemented as part of PLAN-0005.
func LoggedOut(r *web.Request) *web.Response {
	svc := services.From(r)
	if !svc.OIDC.Enabled() {
		return web.Abort(http.StatusNotFound)
	}

	return web.HTML(loggedOutHTML)
}
