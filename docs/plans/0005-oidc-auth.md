# PLAN-0005 Optional OIDC authentication (Authelia)

## Goal

Add optional OpenID Connect (OIDC) authentication to Gitaway—designed to work out of the box with Authelia and any standard OIDC provider—mirroring the existing optional HTTP Basic Auth gate. When enabled via environment variables, web routes, `/api/*`, and Reverb require authentication via a signed cookie issued after the OIDC flow, `/up` remains open, guests are redirected directly to the provider, optional email/group allowlists restrict who may sign in, and a Logout action in the nav clears the cookie.

## Decisions and Intentions

1. **Use Laravel for Go's built-in `go.laravel.com/auth/social` package (no new third-party dependency).**
   - *Why:* `go.laravel.com@v0.4.0` already supports custom OAuth2/OIDC providers via `app.SocialProvider("oidc", social.OAuth2{...})` and `social.UserInfo(...)`, with built-in state and PKCE verification and `FakeSocial` test support. Adding a community package is unnecessary and increases maintenance surface.

2. **Basic Auth and OIDC are mutually exclusive.**
   - *Why:* Running two overlapping auth gates complicates configuration and UX. Startup (`bootstrap/app.go` `Register`) fails fast with a clear error if both `basicauth.Load(env).Enabled()` and `oidcauth.Load(env).Enabled()` are true.

3. **Generic OIDC environment variables with OIDC discovery and explicit endpoint overrides.**
   - *Why:* Generic names work with Authelia as well as other self-hosted IdPs (Authentik, Keycloak, Pocket ID):
     - Required together (all three set, or all three empty; partial config fails startup):
       - `OIDC_ISSUER_URL` (e.g. `https://auth.example.com`)
       - `OIDC_CLIENT_ID`
       - `OIDC_CLIENT_SECRET`
     - Optional:
       - `OIDC_REDIRECT_URI` (passed to `social.OAuth2.RedirectURI`; when empty, Laravel defaults to `/auth/oidc/callback`)
       - `OIDC_SCOPES` (comma- or space-separated; defaults to `openid,profile,email`; when `OIDC_ALLOWED_GROUPS` is set and `groups` is not already included, append `groups` automatically)
       - `OIDC_ALLOWED_EMAILS` (comma-separated, trimmed, lowercased)
       - `OIDC_ALLOWED_GROUPS` (comma-separated, trimmed)
       - `OIDC_AUTHORIZE_URL`, `OIDC_TOKEN_URL`, `OIDC_USERINFO_URL` (optional overrides; when all three are provided, skip OIDC discovery HTTP call—useful for non-standard IdPs and offline tests)
   - Discovery fetches `{issuer}/.well-known/openid-configuration` (trimmed trailing slash) during startup `Register` using a short timeout (`10s`), validating `authorization_endpoint`, `token_endpoint`, and `userinfo_endpoint`.

4. **Lightweight signed cookie gate (`gitaway_oidc`) — no login page and no `users` table migration.**
   - *Why:* Gitaway is a single-user app with a shared `GITHUB_TOKEN`. Matching `basicauth`'s signed cookie pattern (`basicauth/cookie.go`) keeps auth self-contained, avoids unnecessary schema changes, and lets Reverb authenticate the WebSocket upgrade with the same cookie.
   - Cookie format: base64url(JSON payload `{sub, email, name}`) + `.` + base64url(HMAC-SHA256 using `crypt.From(r).Keys()[0]`). Flags match `gitaway_basic`: `Path=/`, host-only (`Domain=""`), `SameSite=Lax`, `HttpOnly=true`, `Secure=r.IsSecure()`.

5. **Optional allowlists (`OIDC_ALLOWED_EMAILS` and `OIDC_ALLOWED_GROUPS`).**
   - *Why:* Allows restricting access to specific users or Authelia groups even if the IdP client allows broader login.
   - Evaluation after `social.User(r, "oidc")`:
     - If `OIDC_ALLOWED_EMAILS` is non-empty, require `profile.EmailVerified` and a case-insensitive match of `profile.Email` against the list (Wait: also note in docs that Authelia returns `email_verified: true` for verified emails).
     - If `OIDC_ALLOWED_GROUPS` is non-empty, inspect `profile.Raw["groups"]` (supporting `[]any` of strings and `[]string`) and require at least one intersection with the allowed groups.
     - If either check fails, return `403 Forbidden` with a clear plain-text message and do not set the cookie.

6. **Protected perimeter: web, `/api/*`, and Reverb protected; `/up` open; Logout route + UI button.**
   - *Why:* Matches Basic Auth's perimeter while respecting browser vs API clients:
     - `/up` stays completely open (no auth middleware).
     - `routes/web.go` registers:
       - `GET /auth/oidc/redirect` — stores safe same-origin `intended` path if passed (or already stored by middleware), calls `social.Redirect(r, "oidc")`.
       - `GET /auth/oidc/callback` — validates callback via `social.User(r, "oidc")`, handles `social.ErrDenied` (`403` message or redirect? Return `403` with clear message so we don't loop back into an immediate redirect!), checks allowlists, issues signed `gitaway_oidc` cookie, redirects to stored `intended` path (or `/`).
       - `POST /auth/oidc/logout` — clears `gitaway_oidc` cookie (MaxAge `-1`) and returns `200`/`302` (Wait: to avoid immediately re-authenticating on `/`, redirect to `/auth/oidc/logged-out` or return a simple static logged-out Inertia/HTML page? Let's use a simple `GET /auth/oidc/logged-out` route skipped by the middleware with a "Signed out" message and a "Sign in again" link to `/auth/oidc/redirect`!).
     - `oidcauth.Web` middleware appended to `m.Web` (runs after `StartSession`): skips `/auth/oidc/*`; allows requests with valid `gitaway_oidc` cookie; for guests, returns `401` if `r.ExpectsJSON()`, otherwise saves the GET request URI in session key `oidc_intended` and redirects to `/auth/oidc/redirect`.
     - `oidcauth.API` middleware appended to `m.API`: allows requests with valid `gitaway_oidc` cookie; otherwise returns `401`.
     - `oidcauth.Reverb` middleware appended to `m.Reverb`: skips `{prefix}/up` and `{prefix}/apps` (reusing the same skip logic as `basicauth.Reverb`); allows requests with valid `gitaway_oidc` cookie; otherwise returns `401`.
     - Inertia shared prop `oidcEnabled` (`bool`): when true, `AppLayout.tsx` renders a subtle `Log out` button on the right side of the top nav that submits `POST /auth/oidc/logout`.

## Implementation Notes

### New package: `oidcauth/`
Follow `basicauth/` conventions closely:
- `oidcauth/doc.go` — package doc naming `PLAN-0005`.
- `oidcauth/config.go` — `Config` struct, `Load(*config.Env) Config`, `Enabled() bool`, `Check(*config.Env) error`, `Allows(profile *social.Profile) bool`, sentinel errors (`ErrIssuerNotSet`, `ErrClientIDNotSet`, `ErrClientSecretNotSet`, `ErrConflictWithBasicAuth`), helper parsers for comma/space-separated lists.
- `oidcauth/discovery.go` — `Endpoints` struct (`AuthorizeURL`, `TokenURL`, `UserInfoURL`), `ResolveEndpoints(ctx, cfg Config) (Endpoints, error)` which uses explicit URLs when all three are set or fetches `{issuer}/.well-known/openid-configuration` with a 10s HTTP timeout.
- `oidcauth/cookie.go` — `issueCookie`, `clearCookie`, `cookieValid`, HMAC-SHA256 signing/verification using `crypt.From(r).Keys()[0]`. Cookie name: `gitaway_oidc`.
- `oidcauth/middleware.go` — `Web`, `API`, and `Reverb` middleware structs with `Handle(r *web.Request, next web.Next) *web.Response`. Also export `IsAuthPath(path string) bool` for `/auth/oidc/redirect`, `/auth/oidc/callback`, `/auth/oidc/logout`, `/auth/oidc/logged-out`.

### New handler package: `handlers/oidcauth/`
Keep routes clean and resource-focused:
- `handlers/oidcauth/doc.go`
- `handlers/oidcauth/oidcauth.go` — `Redirect`, `Callback`, `Logout`, `LoggedOut`.
  - Use `r.Session().Set("oidc_intended", ...)` / `Get` / `Forget` carefully and validate that any redirect target starts with `/` and not `//` (prevent open redirects).
  - On `social.ErrDenied`, return `web.Abort(http.StatusForbidden)` (avoids infinite redirect loop back to Authelia).
  - On allowlist denial, return `web.Abort(http.StatusForbidden)`.
  - On `social.User` other errors, return `web.Fail(err)` (so `ErrInvalidState` is 403 and `*social.ProviderError` is 502).
  - On `LoggedOut`, render a small clean self-contained HTML page (no login page needed, no auth required) with a "You have been signed out" heading and a "Sign in again" link to `/auth/oidc/redirect`.

### Existing files to update
- `services/services.go` — add `OIDC` config (or `OIDCEnabled bool`, `OIDCAllowedEmails []string`, `OIDCAllowedGroups []string`) loaded from `env`.
- `bootstrap/app.go`:
  - In `Register`:
    - Check `basicauth.Check(app.Env())`.
    - Check `oidcauth.Check(app.Env())`.
    - If both `basicauth.Load(app.Env()).Enabled()` and `oidcauth.Load(app.Env()).Enabled()`, return `oidcauth.ErrConflictWithBasicAuth`.
    - If `oidcauth.Load(app.Env()).Enabled()`:
      - Resolve endpoints via `oidcauth.ResolveEndpoints(context.Background(), cfg)`.
      - Register `app.SocialProvider("oidc", social.OAuth2{...})`.
      - Append `oidcauth.Web{}` to `m.Web`, `oidcauth.API{}` to `m.API`, `oidcauth.Reverb{}` to `m.Reverb`.
  - In `share`: expose `"oidcEnabled": services.From(r).OIDC.Enabled()`.
- `routes/web.go` — register `/auth/oidc/redirect`, `/auth/oidc/callback`, `/auth/oidc/logout`, `/auth/oidc/logged-out` only when OIDC is enabled? Registering them unconditionally is simpler, or inside `routes.Web` with a check `if !services.From(r).OIDC.Enabled() { return web.Abort(http.StatusNotFound) }`? Actually `social.Redirect` already returns 404/ErrNotConfigured when not registered; guarding the handlers with `if !services.From(r).OIDC.Enabled() { return web.Abort(http.StatusNotFound) }` keeps disabled apps cleanly returning 404 on `/auth/oidc/*`.
- `resources/js/layouts/AppLayout.tsx` — read `oidcEnabled` from `usePage().props`; when true, render a subtle `Log out` button aligned to the right (`ml-auto`) that runs `router.post('/auth/oidc/logout')`.
- `resources/js/types/` — add `oidcEnabled?: boolean` to shared Inertia page props type if typed.
- Documentation updates (same change, per `AGENTS.md`):
  - `docs/architecture.md` — add `oidcauth/` to packages table and document optional OIDC auth alongside Basic Auth.
  - `docs/development.md` / `README.md` — document OIDC env vars and an Authelia configuration example.

### Testing
Write feature tests in `tests/feature/oidc_auth_test.go`:
- OIDC off leaves app, API, and `/auth/oidc/*` behaving as before (`/auth/oidc/*` returns 404, `/` returns 200).
- Partial OIDC env vars fail startup (naming the missing variable).
- Both Basic Auth and OIDC configured fails startup.
- Guest `GET /` redirects to `/auth/oidc/redirect` and saves intended path.
- Guest `GET /notifications` or JSON request (`Accept: application/json`) gets `401`.
- Guest `GET /api/version` gets `401`.
- `/up` stays `200`.
- Full login flow using `client.FakeSocial("oidc", &social.Profile{...})`: redirect works, callback issues `gitaway_oidc` cookie with `HttpOnly`, `SameSite=Lax`, `Path=/`, host-only, redirects to intended URL, subsequent `GET /` and `GET /api/version` return `200`.
- User cancellation via `client.FakeSocialDenied("oidc")` returns `403` without cookie.
- Allowlist tests:
  - `OIDC_ALLOWED_EMAILS`: matching verified email succeeds; unverified email fails `403`; non-matching email fails `403`.
  - `OIDC_ALLOWED_GROUPS`: matching group succeeds; missing/non-matching group fails `403`.
- Logout: `POST /auth/oidc/logout` clears `gitaway_oidc` cookie and redirects to `/auth/oidc/logged-out` (`200`, accessible without cookie); subsequent `GET /` redirects again.
- Reverb middleware: rejects unauthenticated upgrades, allows valid `gitaway_oidc` cookie, skips `{prefix}/up` and `{prefix}/apps`.
- Discovery test using `httptest.NewServer` serving `/.well-known/openid-configuration` (and testing failure when unreachable or missing required endpoints).

## TODO

- [x] Create `oidcauth/` package (`doc.go`, `config.go`, `discovery.go`, `cookie.go`, `middleware.go`)
- [x] Create `handlers/oidcauth/` package (`doc.go`, `oidcauth.go`)
- [x] Update `services/services.go` to load OIDC configuration
- [x] Wire mutual exclusion check, discovery, `SocialProvider("oidc", ...)`, middleware (`Web`, `API`, `Reverb`), and `oidcEnabled` shared prop in `bootstrap/app.go`
- [x] Register `/auth/oidc/*` routes in `routes/web.go`
- [x] Add optional `Log out` button in `resources/js/layouts/AppLayout.tsx` (and shared prop typing)
- [x] Add feature tests in `tests/feature/oidc_auth_test.go`
- [x] Update `docs/architecture.md`, `docs/development.md`, and `README.md` with OIDC + Authelia setup
- [x] Run `mise run test`, `golangci-lint run ./...`, `npm run types:check`, `npm run check`, and `npm run build`
