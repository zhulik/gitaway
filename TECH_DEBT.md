# Tech Debt

Deliberate shortcuts taken to ship the Gitaway MVP quickly and cleanly.

## 1. Static Classic PAT in `.env` & Unauthenticated `GET /`

- `GITHUB_TOKEN` is read once from the environment in `services.New` and shared for all requests.
- `GET /` has no authentication or authorization guard (`auth.Authenticated` / login flow).
- GitHub's REST `GET /notifications` endpoint only supports Personal Access Tokens (Classic) with the `notifications` scope (or OAuth tokens), not fine-grained PATs.

**Next step:** Add user authentication, per-user encrypted token storage (or OAuth App flow), and policy checks on notification routes before exposing the app beyond localhost.

## 2. Synchronous Sequential Pagination on Every Request

- `github.Client.Notifications` fetches every page sequentially (`per_page=50`, via go-github's `ListNotificationsIter`) directly inside the `GET /` HTTP handler.
- TTFB scales linearly with the number of unread pages (`O(pages)`), and repeated page refreshes burn GitHub REST rate limits.
- There is no `If-Modified-Since` / `ETag` conditional request handling (`304 Not Modified`), no `X-Poll-Interval` backoff, no retry/rate-limit handling, and no safety cap on total pages fetched.

**Next step:** Move notification fetching into a queued background job on a schedule, persist `Last-Modified` / `ETag` headers, honor `X-Poll-Interval`, and add a configurable page limit.

## 3. No Notification Persistence

- Fetched notifications live strictly in request memory; PostgreSQL currently only runs Laravel's default `users`, `sessions`, `cache`, and `jobs` tables.
- There is no offline viewing, historical record, search, filtering, grouping, or local read/archive/triage state.

**Next step:** Create a `notifications` migration and model, upsert fetched threads by GitHub thread ID, and render `GET /` from PostgreSQL while syncing asynchronously.

## 4. Heuristic `subject.url` to `htmlUrl` Mapping

- Clickable GitHub URLs are derived from `subject.url` and `repository.html_url` to avoid `N+1` GitHub API requests per notification.
- Release notifications link to `/releases` rather than the specific tag, `CheckSuite` links to `/actions` rather than the specific run, and `latest_comment_url` deep anchors are ignored.

**Next step:** Optionally resolve exact `html_url` targets during background sync (or lazily on click/redirect) with proper caching.

## 5. Local Development Credentials & Debug Defaults

- `docker-compose.yml`, `.env.example`, and `.env` use static local credentials (`gitaway:gitaway`) with `sslmode=disable`.
- `APP_DEBUG=true` is enabled for local development and exposes detailed error pages.

**Next step:** Externalize secrets for deployed environments, enforce TLS for PostgreSQL connections, and ensure `APP_DEBUG=false` in production.

## 6. No Automated Tests

- Automated tests were explicitly skipped for the MVP; the starter `tests/feature/welcome_test.go` was removed along with the `Welcome` page.
- There is no coverage yet for `github.Client` pagination (pagination), empty/error responses, `subjectHTMLURL` mapping, or Inertia rendering of `Notifications/Index`.

**Next step:** Add unit tests for `github.Client` using a fake `http.RoundTripper` (multi-page results, missing token, API error) and HTTP feature tests for `GET /`.

## 7. Hand-written Tracing Transport for go-github

- `go-github` uses a plain `net/http` client, so it doesn't get the spans and `traceparent` header that `go.laravel.com/httpclient` adds to outgoing requests. `github/tracing.go` is a small `http.RoundTripper` that approximates them with `tracing.Start`, and it can drift from the framework's span conventions (no client span kind, no retry attributes, no `error.type`).

**Next step:** Replace it with the framework's own transport hook if one is exposed, or with `otelhttp` once the framework registers its tracer provider globally.
