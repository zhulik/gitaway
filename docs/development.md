# Development

This page is how to run, test, and change Gitaway. Architecture is in [architecture.md](architecture.md). Sync is in [sync.md](sync.md).

Gitaway is a personal, single-user instance. There is no login page. Keep it on localhost, or set optional HTTP Basic Auth or OIDC authentication before exposing it. Done, Merge, and Ignore change your real GitHub account.

## Prerequisites

- Docker
- [mise](https://mise.jdx.dev)
- A classic personal access token with the `notifications` scope

Merging pull requests needs `repo` (or equivalent repository write access); without it GitHub refuses the merge. Without the `repo` scope, threads in private repositories are shown without an author, and merged pull requests there are never cleared.

The app depends on the published `go.laravel.com` module. `mise install` installs Go, Node, `golangci-lint`, and the Laravel CLI.

## First-time setup

```sh
mise install
npm install
cp .env.example .env   # then set GITHUB_TOKEN
laravel key:generate
mise run db:up
mise run migrate
mise run dev
```

## Local processes

`mise run dev` starts five processes, and stops them all if one fails:

| Process | Command | Purpose |
| --- | --- | --- |
| server | `laravel serve` | Serves the app |
| queue | `laravel queue:work --concurrency=4 --sleep=1` | Syncs from GitHub and marks dismissed notifications as done there |
| schedule | `laravel schedule:work` | Starts a sync and a flush every minute |
| reverb | `laravel reverb:start` | Pushes live updates to the browser |
| vite | `npm run dev:vite` | Builds the frontend |

The HTTP process, queue worker, and scheduler all need to be running for the inbox to fill and stay current. Opening the page never starts a sync. Reverb is needed for live updates.

## Commands

These match the lists in [AGENTS.md](../AGENTS.md) and the mise tasks a developer actually runs:

- Run tests: `mise run test` (filter by name with `go test ./tests/feature -run Posts`). Tests need Docker, start their own PostgreSQL, and run in parallel.
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Lint Go: `golangci-lint run ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)
- Start PostgreSQL: `mise run db:up`
- Stop Docker Compose services: `mise run db:down`
- Run migrations: `mise run migrate`
- Run the five local processes: `mise run dev`
- Build frontend assets through mise: `mise run build`
- Lint Go through mise: `mise run go:lint` / `mise run go:lint-fix`
- Typecheck and lint/format frontend through mise: `mise run npm:check`
- Run tests through mise: `mise run test`
- Lint, typecheck, and check: `mise run check`

Tests need a working Docker daemon so Testcontainers can start PostgreSQL. They do not need `mise run db:up`. Compose PostgreSQL stays for running the app, `laravel migrate`, and local development.

## Docker

Build the image:

```sh
docker build -t gitaway .
```

The image starts the HTTP server by default:

```sh
docker run --rm -p 8000:8000 --env-file .env gitaway
```

Queue workers, the scheduler, and Reverb are other commands of the same binary. Run each in its own container:

```sh
docker run --rm --env-file .env gitaway queue:work
docker run --rm --env-file .env gitaway schedule:work
docker run --rm --env-file .env gitaway reverb:start
```

PostgreSQL stays outside the image. Point `DATABASE_URL` at that database.

The browser reads Reverb connection settings from the runtime Inertia shared prop `reverb` instead of Vite build-time env vars. When `BROADCAST_CONNECTION=reverb`, the HTTP server exposes `key`, `host`, `port`, and `scheme` from `VITE_REVERB_*` (falling back to `REVERB_*`). If `host` is empty, the browser connects to the current page hostname.

When running behind a reverse proxy or ingress that terminates TLS, set `TRUSTED_PROXIES` to a comma-separated list of proxy IPs or CIDR ranges (e.g. `10.0.0.0/8`), or `*` to trust the calling proxy, so `X-Forwarded-*` headers are honored for redirects and generated URLs.

## Optional Basic Auth

Set both `BASIC_AUTH_USERNAME` and `BASIC_AUTH_PASSWORD` to require HTTP Basic Auth on the app and on Reverb. Leave both empty to keep the current open localhost behavior. If only one is set, every command refuses to start.

Internet exposure needs HTTPS, and Reverb must be on the same hostname as the app so the browser can send the signed cookie issued after a successful Basic Auth check. App requests still need the Basic Auth header on every request.

## Optional OIDC Auth (Authelia)

OIDC authentication is mutually exclusive with Basic Auth; startup fails if both are configured. When enabled, web routes, `/api/*`, and Reverb require a signed `gitaway_oidc` cookie while `/up` remains open. Guests are redirected directly to the provider, and a `Log out` button appears in the navigation bar.

Required together (all three set, or all three empty):

- `OIDC_ISSUER_URL` — e.g. `https://auth.example.com`
- `OIDC_CLIENT_ID`
- `OIDC_CLIENT_SECRET`

Optional:

- `OIDC_REDIRECT_URI` — defaults to `/auth/oidc/callback` on `APP_URL`
- `OIDC_SCOPES` — comma- or space-separated; defaults to `openid,profile,email` (`groups` is added automatically when `OIDC_ALLOWED_GROUPS` is set)
- `OIDC_ALLOWED_EMAILS` — comma-separated list of allowed verified email addresses
- `OIDC_ALLOWED_GROUPS` — comma-separated list of allowed group claims
- `OIDC_AUTHORIZE_URL`, `OIDC_TOKEN_URL`, `OIDC_USERINFO_URL` — explicit endpoint overrides; when all three are set, startup skips `/.well-known/openid-configuration` discovery

Example Authelia configuration:

```ini
OIDC_ISSUER_URL=https://auth.example.com
OIDC_CLIENT_ID=gitaway
OIDC_CLIENT_SECRET=your-secret
OIDC_ALLOWED_GROUPS=gitaway-users
```

Register `https://<your-gitaway-host>/auth/oidc/callback` as the redirect URI in Authelia's `identity_providers.oidc.clients` configuration.

## Changing the project

1. Read [AGENTS.md](../AGENTS.md).
2. Load the matching skill under [`.agents/skills/`](../.agents/skills/).
3. Update `docs/` in the same change when layout, a main process, sync, local setup, commands, or a documented limitation changes.
4. Use `/doit` when that workflow is requested.

Known shortcuts are listed in [TECH_DEBT.md](TECH_DEBT.md). Archived plans live in [plans/](plans/).

## `/doit`

`/doit` is a numbered plan, implementation, archive, and commit workflow. Invoke `/doit` with the change you want. Answer the questions. Review the draft in `docs/drafts/`. Approve explicitly. Review the implementation. Approve again so the plan is archived under [plans/](plans/) and committed.

The full workflow is [`.agents/skills/doit/SKILL.md`](../.agents/skills/doit/SKILL.md). That skill is the source of truth.

## See also

- [architecture.md](architecture.md)
- [sync.md](sync.md)
- [TECH_DEBT.md](TECH_DEBT.md)
- [plans/](plans/)
- [README.md](../README.md)
- [AGENTS.md](../AGENTS.md)
