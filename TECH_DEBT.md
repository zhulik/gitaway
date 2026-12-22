# Tech Debt

Deliberate shortcuts taken to ship the Gitaway MVP quickly and cleanly.

## 1. Static Classic PAT in `.env` & Unauthenticated `GET /`

- `GITHUB_TOKEN` is read once from the environment in `services.New` and shared for all requests.
- `GET /` has no authentication or authorization guard (`auth.Authenticated` / login flow).
- GitHub's REST `GET /notifications` endpoint only supports Personal Access Tokens (Classic) with the `notifications` scope (or OAuth tokens), not fine-grained PATs.

**Next step:** Add user authentication, per-user encrypted token storage (or OAuth App flow), and policy checks on notification routes before exposing the app beyond localhost.

## 2. Background Sync Trade-offs

- Notification syncing runs in a scheduled background job (`jobs.SyncNotifications`) every minute, with a full sweep at minute 30 of each hour. The HTTP process, a queue worker, and the scheduler must all be running for the inbox to stay current after the first visit.
- `If-Modified-Since` / `304 Not Modified` is deliberately not used because GitHub's `Last-Modified` on `/notifications` tracks the newest thread's activity rather than read/done removals; instead, a 1-request `per_page=1` head probe checks both the newest thread and `Link: rel="last"` total count. When GitHub omits `rel="last"`, the sync falls back to a full sweep.
- There is no `X-Poll-Interval` dynamic backoff or configurable page cap on full sweeps.

## 3. Single-User Notification Persistence

- Unread notifications are persisted in PostgreSQL (`notifications` table) and `GET /` reads directly from the database.
- The table has no `user_id` column yet (tied to TECH_DEBT #1), and only unread threads are mirrored.

## 4. Heuristic `subject.url` to `htmlUrl` Mapping

- Clickable GitHub URLs are derived from `subject.url` and `repository.html_url` to avoid `N+1` GitHub API requests per notification.
- Release notifications link to `/releases` rather than the specific tag, `CheckSuite` links to `/actions` rather than the specific run, and `latest_comment_url` deep anchors are ignored.

**Next step:** Optionally resolve exact `html_url` targets during background sync (or lazily on click/redirect) with proper caching.

## 5. Local Development Credentials & Debug Defaults

- `docker-compose.yml`, `.env.example`, and `.env` use static local credentials (`gitaway:gitaway`) with `sslmode=disable`.
- `APP_DEBUG=true` is enabled for local development and exposes detailed error pages.

**Next step:** Externalize secrets for deployed environments, enforce TLS for PostgreSQL connections, and ensure `APP_DEBUG=false` in production.

## 6. Incomplete GitHub Client Coverage

- Feature tests cover notification sync, first-visit rendering, and Refresh, using a fake GitHub HTTP server.
- There is still no dedicated coverage for missing `GITHUB_TOKEN`, GitHub API error responses, or `subjectHTMLURL` mapping.

**Next step:** Add focused tests for token/auth failures and `subjectHTMLURL` mapping.

## 7. Hand-written Tracing Transport for go-github

- `go-github` uses a plain `net/http` client, so it doesn't get the spans and `traceparent` header that `go.laravel.com/httpclient` adds to outgoing requests. `github/tracing.go` is a small `http.RoundTripper` that approximates them with `tracing.Start`, and it can drift from the framework's span conventions (no client span kind, no retry attributes, no `error.type`).

**Next step:** Replace it with the framework's own transport hook if one is exposed, or with `otelhttp` once the framework registers its tracer provider globally.
