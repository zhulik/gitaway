# Tech Debt

Deliberate shortcuts taken to ship the Gitaway MVP quickly and cleanly.

## 1. Static Classic PAT in `.env` & Single-User Access

- `GITHUB_TOKEN` is read once from the environment in `services.New` and shared for all requests.
- Optional HTTP Basic Auth (`BASIC_AUTH_USERNAME` and `BASIC_AUTH_PASSWORD`) is the exposure guard for putting this instance on the internet. There is still no multi-user login, session authentication, or per-route policy. Routes that change the GitHub account stay reachable to anyone who has the Basic Auth credentials, or to anyone who can reach the app when Basic Auth is off.
- The `notifications` broadcast channel is public. When Basic Auth is on, Reverb accepts a WebSocket only with the signed cookie or the same Basic Auth credentials, so the channel is gated at connect time. When Basic Auth is off, anyone who can reach Reverb learns when the inbox changes. Reverb is bound to `127.0.0.1` through `REVERB_SERVER_HOST`.
- GitHub's REST `GET /notifications` endpoint only supports Personal Access Tokens (Classic) with the `notifications` scope (or OAuth tokens), not fine-grained PATs.

**Next step:** Add multi-user login, per-user encrypted token storage (or OAuth App flow), and policy checks on every route, and a private broadcast channel. Basic Auth remains the optional internet exposure guard until that lands.

## 2. Background Sync Trade-offs

- Notification syncing runs in a scheduled durable workflow (`workflows.SyncNotifications`) started every minute via `workflow.StartOnce`, with a full sweep every 30 minutes. The HTTP process, a queue worker (on the `workflows` and default queues), and the scheduler must all be running for the inbox to fill and stay current; opening the page never starts a sync. Reverb is needed for live updates; without it the page falls back to polling every 5 minutes.
- `If-Modified-Since` / `304 Not Modified` is deliberately not used because GitHub's `Last-Modified` on `/notifications` tracks the newest thread's activity rather than read/done removals; instead, a 1-request `per_page=1` head probe checks both the newest thread and `Link: rel="last"` total count. When GitHub omits `rel="last"`, the sync falls back to a full sweep.
- "Done" and ignoring an author hide rows at once and reach GitHub later through `jobs.FlushGitHubWrites`, one write per second. A large batch takes several runs, and rows whose write keeps failing come back after 5 attempts.
- Ignoring repositories calls GitHub inside the request, one per second, so ignoring many at once keeps that request open.
- Read threads have no row, so the cleanup jobs list the whole GitHub inbox on each run (hourly, on Refresh, and when a rule is enabled) and mark at most 100 threads done. The pull request rules also look up every listed and read pull request each time.
- If a flush deletes a row between a sync's fetch and its store, the row can reappear until the next sync.
- A flush can hold a worker for 50 seconds, so the queue worker needs `--concurrency` above 1 to keep syncs and broadcasts moving.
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

- Feature tests cover syncing, triage, dismissals, ignores, and settings against a fake GitHub HTTP server. Unit tests cover a missing `GITHUB_TOKEN` and `subjectHTMLURL` mapping. The write endpoints have not been exercised against the real API.

**Next step:** Exercise the write endpoints against the real GitHub API.

## 7. Hand-written Tracing Transport for go-github

- `go-github` uses a plain `net/http` client, so it doesn't get the spans and `traceparent` header that `go.laravel.com/httpclient` adds to outgoing requests. `github/tracing.go` is a small `http.RoundTripper` that approximates them with `tracing.Start`, and it can drift from the framework's span conventions (no client span kind, no retry attributes, no `error.type`).

**Next step:** Replace it with the framework's own transport hook if one is exposed, or with `otelhttp` once the framework registers its tracer provider globally.
