# Development

This page is how to run, test, and change Gitaway. Architecture is in [architecture.md](architecture.md). Sync is in [sync.md](sync.md).

Gitaway is a personal, single-user instance. There is no login page. Keep it on localhost, or set optional HTTP Basic Auth before exposing it. Done, Merge, and Ignore change your real GitHub account.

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

## Optional Basic Auth

Set both `BASIC_AUTH_USERNAME` and `BASIC_AUTH_PASSWORD` to require HTTP Basic Auth on the app and on Reverb. Leave both empty to keep the current open localhost behavior. If only one is set, every command refuses to start.

Internet exposure needs HTTPS, and Reverb must be on the same hostname as the app so the browser can send the signed cookie issued after a successful Basic Auth check. App requests still need the Basic Auth header on every request.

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
