# PLAN-0003 Add GitHub Actions CI, golangci-lint, and a GHCR image

## Goal

Add GitHub Actions CI to Gitaway. Every pull request, every push to `main`, and every published GitHub release should check out the code, lint it, run the tests, and build a Docker image. The image is pushed to GitHub Container Registry only when a release is published.

The workflow stays one file with three jobs: Go, npm, and Docker. Tools on the Go and npm jobs come from `mise.toml` through `jdx/mise-action`. The first `golangci-lint` config is permissive. A stricter config is a later change.

## Decisions

### One workflow, three jobs

The user asked for two jobs, one for Go and one for npm, and later agreed to a third Docker job. The jobs are:

- `go` — install Go and `golangci-lint` with mise, start PostgreSQL, run `golangci-lint`, run `go test ./...`
- `npm` — install Node with mise, `npm ci`, run `npm run types:check`, `npm run check`, and `npm run build`
- `docker` — wait for `go` and `npm`, build the multi-stage image, push only on a published release

`go` and `npm` run in parallel. `docker` needs both, so a broken lint, test, typecheck, or frontend build never produces an image.

Intention: keep the workflow small, and keep Go and frontend checks independent until the image build.

### Triggers: pull requests, `main`, and published releases

The workflow runs on:

- `pull_request`
- `push` to `main`
- `release` with `types: [published]`

Intention: lint, test, and image build run on every review and on `main`. Publishing a GitHub release is the moment the image becomes public. Draft releases do not publish an image. The `published` type covers both a full release and a prerelease.

### Build the image always, push only on release

On pull requests and `main`, the Docker job builds the image and does not push. On a published release, it logs in to GHCR with `GITHUB_TOKEN` and pushes.

Intention: every change proves the Dockerfile still builds, and GHCR only receives images that someone released.

### Image name and tags

The image is `ghcr.io/<owner>/<repo>`, lowercased, from `github.repository`.

On a published release:

- always tag with the release tag name, the version id (`github.event.release.tag_name`, for example `v1.2.3`)
- also tag `latest` only when that release is GitHub's latest release

The release `published` payload does not include the "Set as latest release" checkbox. After publish, the Docker job asks `GET /repos/{owner}/{repo}/releases/latest` and adds `latest` only when that response's `tag_name` equals the release that just published. A prerelease is never `latest`. A full release published with the latest checkbox unchecked keeps the previous `latest` image tag.

Intention: match the GitHub release UI. The version tag always identifies the release. `latest` follows GitHub's latest release, including the checkbox.

### GHCR login uses `GITHUB_TOKEN`

The Docker job requests `packages: write` and `contents: read`. It logs in to `ghcr.io` with `docker/login-action` and `${{ secrets.GITHUB_TOKEN }}`. No extra registry secret.

Intention: a release in this repository can publish its own image. Fork pull requests still build, and they do not push.

### `mise-action` installs tools from `mise.toml`

Go and npm jobs use `actions/checkout` and `jdx/mise-action`. Each job installs only the tools it needs:

- `go` job: `go` and `golangci-lint`
- `npm` job: `node`

The Docker job does not install mise. The Dockerfile uses official Node and Go images whose versions match `mise.toml`.

Pin current major action versions in the workflow: `actions/checkout@v7`, `jdx/mise-action@v5`, `docker/setup-buildx-action@v4`, `docker/login-action@v4`, `docker/metadata-action@v6`, `docker/build-push-action@v7`.

Intention: local and CI tool versions stay in `mise.toml`. The user asked to use `mise-action`. Installing only the tools a job needs keeps the jobs simple and faster.

### Cache tools, Go modules, npm, and Docker layers

- `mise-action` keeps its default tool cache
- the `go` job caches `~/go/pkg/mod` and `~/.cache/go-build`, keyed by `go.sum`
- the `npm` job caches `~/.npm`, keyed by `package-lock.json`, then runs `npm ci`
- the Docker job uses Buildx with `cache-from: type=gha` and `cache-to: type=gha,mode=max`

Intention: the user asked to use caches extensively without making the workflow complicated.

### Remove the local `go.laravel.com` replace

`go.mod` currently has:

```
replace go.laravel.com => /home/zhulik/.laravel/sources/go-bdd20a02b409/go-framework
```

Remove that replace. Commit the `go.mod` / `go.sum` that resolve `go.laravel.com v0.4.0` from the public module proxy (`https://github.com/laravel/go-framework`, tag `v0.4.0`). After the change, `go list -m go.laravel.com` must print `go.laravel.com v0.4.0` with no replace.

Intention: CI and Docker cannot see a path on one developer's machine. The user asked to use the published `go.laravel.com` module.

### Remove Rust from `mise.toml`, keep the Laravel CLI

Remove `rust = "stable"` from `mise.toml`. Keep `"github:laravel/cli" = "v0.2.7"`.

The Laravel CLI is a prebuilt binary. mise's GitHub backend already installs it at a path like `.../github-laravel-cli/0.2.7/laravel`. This Go app does not compile the CLI, and it does not need a Rust toolchain. After the edit, `mise install` must still install the CLI, and `laravel --version` must print `Laravel CLI 0.2.7`.

Intention: the user asked to drop Rust and to keep the CLI reinstallable afterwards.

### Permissive `golangci-lint` config

Add `golangci-lint` to `mise.toml`, pinned to `2.16.0`.

Add `.golangci.yml` with golangci-lint v2 and `linters.default: standard`. That enables the default set only: `errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`. Do not enable `all`, and do not turn on extra revive or gocritic rules. A stricter config is out of scope.

CI runs `golangci-lint run ./...`. Also switch the Go half of `mise` task `check` from `go vet ./...` to `golangci-lint run ./...`, because `govet` is already inside that default set.

The current tree already fails the default set:

```
jobs/triage.go:41:2: ineffectual assignment to rules (ineffassign)
```

`triage` loads rules once before lookups and never uses that first `rules` value. It reloads rules after the lookups. Keep the first load as a fail-fast check, and discard the unused value:

```go
if _, err = loadTriageRules(ctx); err != nil {
    return err
}
```

If the permissive run reports any other finding, fix that finding too. Do not add `//nolint` to silence the default set. The documentation comment on `triage` must name `PLAN-0003`. If `triage` already names an earlier plan, keep that id and append this one.

Intention: CI needs a green permissive linter now. Tightening the config is a separate plan.

### Frontend checks stay in the npm job

The npm job runs the checks the repo already has:

- `npm run types:check`
- `npm run check`
- `npm run build`

Intention: the user asked for a separate npm job. These are the project's existing frontend gates.

### Go tests use a PostgreSQL service

Feature tests use `laraveltest.RefreshDatabase` and PostgreSQL. The `go` job starts `postgres:17-alpine`, matching `docker-compose.yml`, with user `gitaway`, password `gitaway`, and database `gitaway`. The job sets:

```
DATABASE_URL=postgres://gitaway:gitaway@127.0.0.1:5432/gitaway?sslmode=disable
```

The database user in the official Postgres image can create databases, which `RefreshDatabase` needs. Tests do not need Redis: `tests/tests.go` already switches cache, session, and queue to memory or sync. Tests also do not need a frontend build; Laravel's Vite helpers still render without `public/build`.

Intention: `go test ./...` must run on a clean GitHub runner with no `.env` file.

### Multi-stage Dockerfile

Add a `Dockerfile` with three stages:

1. **frontend** — Alpine Node image matching `mise.toml` (`node:24.19.0-alpine`). Copy `package.json` and `package-lock.json`, `npm ci`, copy the frontend sources, `npm run build`. Output is `public/build`.
2. **backend** — Alpine Go image matching `mise.toml` (`golang:1.27.5-alpine`). Copy `go.mod` and `go.sum`, `go mod download`, copy the Go sources, `CGO_ENABLED=0 go build -o /app/app .`. The published `go.laravel.com` module is enough; the image must not use a local replace.
3. **runtime** — `alpine:3.23` with CA certificates, a non-root user, the binary, `public/` (including the Vite build and `favicon.ico`), and the `storage/` tree.

The user asked for Alpine on the build stages and on the result image.

The runtime working directory is the directory that holds the binary, `public/`, and `storage/`, which is what Laravel's deployment guide expects. Set `SERVER_HOST=0.0.0.0` and `SERVER_PORT=8000` so the process accepts connections from outside the container. `ENTRYPOINT` is the binary. The default command is no arguments, which starts the HTTP server. The same image also runs the other processes:

```
docker run IMAGE queue:work
docker run IMAGE schedule:work
docker run IMAGE reverb:start
```

Do not start those processes in one container. Do not add a process manager. PostgreSQL stays outside the image.

Add a `.dockerignore` that keeps `.git`, `node_modules`, `public/build`, `.env`, and other local junk out of the build context.

Intention: the user asked for a multi-stage image. Gitaway's production shape is one binary plus `public/` and `storage/`, with queue, scheduler, and Reverb as other commands of that same binary.

### Development docs

Root `README.md` is now a short docs index. Put the setup and image notes in `docs/development.md`, and update the command lists in `docs/development.md` and `AGENTS.md`. Mention the published `go.laravel.com` module, `mise install` without Rust, `golangci-lint`, PostgreSQL for tests, and how to build or run the Docker image, including the extra commands.

This plan started as `PLAN-0002`. `docs/plans/0002-project-documentation.md` landed on `main` before this work was archived, so the archived plan is `PLAN-0003`.

Intention: the local setup and the image commands should match what CI now does, and they belong on the development page.

### Out of scope

- A strict or `default: all` golangci-lint config
- Pushing images on `main` or on pull requests
- Multi-arch image builds
- Running PostgreSQL, the queue worker, the scheduler, and Reverb inside one container
- Publishing the image to a registry other than GHCR
- Changing application behavior beyond the `triage` ineffassign fix and the files this plan names

## Implementation notes

Follow the project skills only where they apply. This plan is mostly CI, Docker, and tool config. Read Laravel for Go's `deployment.md` and `testing.md` before writing the Dockerfile or the test job. Match existing file style. Do not add a second workflow file.

### `go.mod` and tools

1. Remove the `replace` line from `go.mod`. Run `go mod tidy`. Confirm `go list -m go.laravel.com` is `v0.4.0` with no filesystem replace.
2. Edit `mise.toml`: drop `rust`, add `golangci-lint = "2.16.0"`, leave the Laravel CLI pin in place. Update `tasks.check` to run `golangci-lint run ./... && npm run types:check && npm run check`.
3. Run `mise install`, then `laravel --version`.

### Lint

1. Add `.golangci.yml`:

```yaml
version: "2"
linters:
  default: standard
```

2. Fix the unused first `rules` assignment in `jobs/triage.go`. Name `PLAN-0003` on `triage`.
3. Run `golangci-lint run ./...` and fix any remaining default-set findings.

### Workflow

Add `.github/workflows/ci.yml`.

Suggested shape:

- `concurrency` that cancels an older run of the same workflow and ref
- `go` job: checkout, `mise-action` with `install_args` for `go` and `golangci-lint`, Go caches, Postgres service with a health check, `golangci-lint run ./...`, `go test ./...` with `DATABASE_URL`
- `npm` job: checkout, `mise-action` with `install_args` for `node`, npm cache, `npm ci`, `npm run types:check`, `npm run check`, `npm run build`
- `docker` job: `needs: [go, npm]`, checkout, Buildx, metadata, build with GHA cache, `push: ${{ github.event_name == 'release' }}`, login only on release

On release, compute tags as:

- `ghcr.io/<lowercase owner/repo>:<tag_name>`
- plus `:latest` when `gh api repos/${{ github.repository }}/releases/latest --jq .tag_name` equals that tag

`docker/metadata-action` may generate the version tag. Do not use `flavor: latest=auto` alone, because that would mark every non-prerelease as `latest` and would ignore the GitHub latest checkbox.

Give the release push `packages: write`. Keep other jobs at `contents: read`.

### Docker

Write `Dockerfile` and `.dockerignore` as decided above. Pin the Node and Go image tags to the versions in `mise.toml`, using the Alpine variants. Use `alpine:3.23` for the runtime stage. Install CA certificates in the runtime stage. Create the `storage/` directories the app writes to. Run as a non-root user that can write `storage/`.

A local smoke check after the image builds:

```
docker build -t gitaway:ci .
docker run --rm gitaway:ci --help
```

`--help` is enough to prove the binary starts. Do not require a full production stack for this plan.

### Verification

- `mise install` and `laravel --version`
- `go list -m go.laravel.com` shows the published module
- `golangci-lint run ./...`
- `go test ./...` with PostgreSQL up
- `npm run types:check`
- `npm run check`
- `npm run build`
- `docker build -t gitaway:ci .`
- `gofmt -w .` if the triage fix changes Go

The implementer cannot run GitHub Actions from this workspace unless a remote exists. Local equivalents above are the verification. Say that the workflow file itself was not executed on GitHub if that is still true.

## TODO

- [x] Remove the local `go.laravel.com` replace and tidy modules against the published `v0.4.0`
- [x] Remove Rust from `mise.toml`, keep the Laravel CLI, add pinned `golangci-lint`, and confirm `laravel --version` after `mise install`
- [x] Add the permissive `.golangci.yml` and switch `mise` task `check` to `golangci-lint`
- [x] Fix the unused `rules` assignment in `jobs/triage.go` and any other default-set lint findings
- [x] Add `.github/workflows/ci.yml` with `go`, `npm`, and `docker` jobs, mise-action, caches, Postgres, and GHCR push on latest-aware release tags
- [x] Add the multi-stage `Dockerfile` and `.dockerignore`
- [x] Update `docs/development.md` and `AGENTS.md` for the published framework module, lint, and the image commands
- [x] Run lint, tests, frontend checks, and a local Docker build
