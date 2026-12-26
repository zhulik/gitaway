# Architecture

Gitaway is a personal, single-user notification manager for GitHub. The browser talks to an HTTP app that reads the inbox from PostgreSQL. A scheduler starts a notification sync and a GitHub write flush every minute. A queue worker runs those jobs against GitHub and writes the results back to PostgreSQL. Reverb pushes inbox and sync-history changes to open pages.

Framework layout, handler verbs, and Laravel for Go APIs live in the [Laravel for Go documentation](https://laravel.com/go/docs) and the [`writing-laravel-go-apps`](../.agents/skills/writing-laravel-go-apps/SKILL.md) skill. This page covers Gitaway only.

## Runtime

```mermaid
flowchart LR
  Browser[Browser]
  App[HTTP app]
  Queue[Queue worker]
  Scheduler[Scheduler]
  Reverb[Reverb]
  DB[(PostgreSQL)]
  GitHub[GitHub]

  Browser --> App
  Browser --> Reverb
  App --> DB
  App --> GitHub
  Scheduler --> Queue
  Queue --> DB
  Queue --> GitHub
  App --> Reverb
  Queue --> Reverb
  Reverb --> Browser
```

Opening the inbox reads PostgreSQL. It does not start a sync. The HTTP process, queue worker, and scheduler all need to be running for the inbox to fill and stay current. Reverb is needed for live updates; without it the pages poll every 5 minutes.

## Packages

| Package | Owns |
| --- | --- |
| `actions/` | Dismiss, ignore repository, ignore author, merge pull requests, and the cached GitHub viewer. |
| `github/` | GitHub API client for notifications, subjects, merges, marking threads done, and ignoring a repository. |
| `basicauth/` | Optional HTTP Basic Auth for the app and Reverb. |
| `oidcauth/` | Optional OIDC authentication (discovery, allowlists, signed cookie, and middleware for web, API, and Reverb). |
| `jobs/` | `FlushGitHubWrites` and the cleanup jobs queued when a settings rule is turned on. |
| `workflows/` | `SyncNotifications` durable workflow that pulls, triages, cleans up, and marks dismissed threads done. |
| `events/` | `NotificationsChanged`, `NotificationSyncsChanged`, and `GitHubWritesPending`. Payloads stay empty because the channels are public. |
| `listeners/` | Queues `FlushGitHubWrites` when `GitHubWritesPending` fires. |
| `handlers/` | Inbox, sync history, merge, ignore, and settings HTTP handlers. |
| `models/` | Notifications, ignored authors, settings, sync history, and query scopes such as `Visible`. |
| `resources/js/` | Inertia pages: `Notifications/Index`, `Syncs/Index`, `Syncs/Show`, and `Settings/Edit`. |

Inbox URLs: `/` is the full inbox. `/repositories/{owner}/{repo}` filters to one repository. Sort uses `sort` (`name`, `updated`, `count`) and `dir` (`asc`, `desc`). The default `count` + `desc` is omitted from the query string.

## Main processes

### Inbox reads

`GET /` and `GET /repositories/{owner}/{repo}` load visible notifications from PostgreSQL (`NotDismissed` and `Triaged`). Rows still waiting for triage stay hidden and show up in `pendingCount`. The page uses the cached viewer id when a sync has already looked it up, so the request does not wait on GitHub.

### Sync

The scheduler starts `workflows.SyncNotifications` every minute via `workflow.StartOnce`. Refresh (`POST /notifications/sync`) starts `workflows.SyncNotifications{Refresh: true}` asynchronously and returns back immediately. Details are in [sync.md](sync.md).

### Triage

After a fetch, the sync looks up who opened each new or changed thread (up to 200 lookups per run). Threads from ignored authors are dismissed. Merged or closed pull requests are dismissed when those settings are on, unless the notification is a direct request (mention, team mention, assign, or review requested). Rows that cannot be looked up yet wait for the next run.

### Done and GitHub flush

Done (`DELETE /notifications`) hides matching rows immediately and leaves them in the table until GitHub confirms. `GitHubWritesPending` queues `FlushGitHubWrites`. The scheduler also runs that flush every minute. The flush marks dismissed threads done on GitHub, one write per second. After 5 failed attempts a row is shown again.

### Ignore repository

Ignoring a repository (`POST /ignored-repositories`) writes to GitHub during the request, one repository per second, then dismisses that repository's notifications. A repository GitHub refuses to ignore keeps its notifications.

### Ignore author

Ignoring an author (`POST /ignored-authors`) stores a local ignore and dismisses that author's notifications. GitHub is told later through the same flush as Done. Settings can stop ignoring an author (`DELETE /ignored-authors/{ignored_author}`).

### Merge

Merge (`POST /pull-request-merges`) re-checks each open, non-draft pull request on GitHub, merges it during the request, then dismisses matching notifications. It stops at the first failure so later pull requests stay in the list.

### Settings cleanup

`GET /settings` and `PUT /settings` manage three rules: dismiss merged pull requests, dismiss closed pull requests, and mark read GitHub threads done. Turning a rule on queues the matching cleanup jobs. A scheduled full sync also runs the enabled cleanup. See [sync.md](sync.md).

### Live updates

Inbox pages listen on the public `notifications` channel. Sync history pages listen on the public `syncs` channel. Events carry no notification data. When Reverb is unavailable, pages poll every 5 minutes. The inbox also polls every 5 seconds while rows are waiting for triage.

### Optional Basic Auth and OIDC

There is no login page. One `GITHUB_TOKEN` is shared for every request. Basic Auth and OIDC are mutually exclusive; startup fails if both are configured.

- **Basic Auth:** `BASIC_AUTH_USERNAME` and `BASIC_AUTH_PASSWORD` must both be set or both be empty. When set, the app and Reverb require HTTP Basic Auth.
- **OIDC (e.g. Authelia):** `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID`, and `OIDC_CLIENT_SECRET` must all be set or all be empty. When set, Gitaway discovers endpoints via `/.well-known/openid-configuration` (unless `OIDC_AUTHORIZE_URL`, `OIDC_TOKEN_URL`, and `OIDC_USERINFO_URL` are all provided), redirects guests through `go.laravel.com/auth/social`, enforces optional email/group allowlists, issues a signed `gitaway_oidc` cookie (excluded from `EncryptCookies` so API and Reverb middleware can verify it), and exposes a Logout action in the navigation bar. `/up` stays open.

### Observability

Gitaway does not expose a `/metrics` HTTP endpoint. Instead, `metrics/` pushes OpenTelemetry metrics (including Go runtime metrics, HTTP server metrics: `http.server.request.count`, `http.server.request.duration`, and `http.server.active_requests` labeled by method, route pattern, and status code, unread notifications gauge `gitaway.notifications.unread`, sync notification outcome counter `gitaway.sync.notifications.count` with `outcome` attribute values `imported`, `updated`, `removed`, `dismissed`, `marked_done`, and merged pull requests counter `gitaway.pull_requests.merged`) over OTLP/HTTP when `OTEL_EXPORTER_OTLP_ENDPOINT` (with `/v1/metrics` appended) or `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` is set, respecting `OTEL_SDK_DISABLED=true` and `OTEL_METRICS_EXPORTER=none`. Shared variables (`OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`) work for both Laravel tracing and Gitaway metrics.

The multi-user gap is recorded in [TECH_DEBT.md](TECH_DEBT.md).

## See also

- [sync.md](sync.md) — notification sync walkthrough
- [development.md](development.md) — setup, commands, and how to change the project
- [TECH_DEBT.md](TECH_DEBT.md) — known shortcuts
- [plans/](plans/) — archived plans
- [README.md](../README.md) — product page and docs index
- [AGENTS.md](../AGENTS.md) — agent conventions and documentation rules
