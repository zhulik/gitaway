# PLAN-0004 Parallel tests with a private database per test

## Goal

Enable the `paralleltest` linter and make every Gitaway test able to run at the same time as every other test, with no shared database state. Tests stop using the shared Compose or CI PostgreSQL. Each test that needs the application gets its own PostgreSQL database on a Testcontainers server. Isolation comes from that private database. Transaction rollback is not the isolation mechanism.

## Decisions

### Enable `paralleltest` with its default rules

`.golangci.yml` currently lists `paralleltest` under `# Enable later, one by one:`. Remove it from `linters.disable`. Leave the linter settings at their defaults: every top-level `Test` function and every `t.Run` subtest must call `t.Parallel()`, and incorrect uses of `t.Parallel()` still fail.

Intention: the user asked to fix the `paralleltest` linter, and asked for every test to run concurrently with every other test. Default `paralleltest` rules match that, including subtests.

### Every test and subtest calls `t.Parallel()`

Add `t.Parallel()` as the first statement of every `func Test...` in `tests/feature/` and of every `t.Run` callback. That includes table-driven subtests such as `TestMergeIsRejectedWhenTheNotificationCannotBeMerged`, and the nested cases in `TestSyncNotifications`.

Go 1.22 and later give each loop iteration its own loop variable, and this module is `go 1.27`, so table-driven subtests may close over `test` after `t.Parallel()`.

Intention: `go test` only runs a test concurrently after that test calls `t.Parallel()`. The linter then keeps later tests from forgetting the call.

### One Testcontainers PostgreSQL for the test process, one database per test

Start `postgres:17-alpine` with `github.com/testcontainers/testcontainers-go/modules/postgres` once per test process, the first time a test needs a database. Reuse that container for every later test in the same process. Testcontainers' reaper may stop the container when the process exits.

Each call that builds an application for a test creates a new database on that server, migrates it, points that application at it, and drops it when the test ends.

Do not start one container per test. Do not keep using the Compose database on `127.0.0.1:5432`. Do not use Laravel's numbered copies (`gitaway_test_1`, `gitaway_test_2`, …).

Intention: the user asked for Testcontainers instead of the shared PostgreSQL, and said they do not care about the exact cooking method as long as tests share no state. One server keeps Docker cheap. A private database per test is the isolation.

### Isolation is a private database, not `RefreshDatabase`

Remove `laraveltest.RefreshDatabase` from `tests.New`. `RefreshDatabase` puts every test of a package on one shared copy and hides writes behind a rolled-back transaction. Concurrent inserts of the same unique key then wait on each other, and uncommitted rows stay invisible to other connections. The user said that transaction isolation is not enough.

After this change, a test's writes commit to that test's own database. `client.Create`, `client.AssertDatabaseHas`, `model.Query` with `client.Context()`, and jobs run through `client.Attempt` keep working because they use the application's default connection. They no longer depend on a test transaction.

`tests.New` must override `DATABASE_URL` so a test never reads the development database from `.env`. Tests that call `laravel.New` directly, such as the Basic Auth startup tests, must also avoid the development `DATABASE_URL`. If those tests boot far enough to open a database, point them at a private Testcontainers database too. If they fail before any query, they still must not require Compose PostgreSQL.

Intention: each test owns its rows for the whole test, and another test cannot see or lock them.

### Cook each test database from a migrated template

On the Testcontainers server:

1. Create a template database and run the application's migrations on it once (`bootstrap.Options().Migrations`, plus any package migrations Laravel would add). Close every connection to the template afterwards.
2. For each test, `CREATE DATABASE <unique_name> TEMPLATE <template>`.
3. On cleanup, `DROP DATABASE IF EXISTS <unique_name> WITH (FORCE)`.

Database names must be unique, valid PostgreSQL identifiers, and at most 63 bytes. A monotonic counter plus a short prefix is enough.

Raise the container's `max_connections` well above the default 100, because many tests will run at once. In `tests.New`, set `DB_MAX_CONNECTIONS` to a small number (1 or 2). Laravel's default pool is 10 connections per application; about ninety parallel tests would otherwise exhaust the server.

Intention: cloning a migrated template is faster than migrating from scratch in every test, and a small pool keeps parallel tests inside the server's connection limit.

### Tests need Docker, not `mise run db:up`

Local tests need a working Docker daemon so Testcontainers can start PostgreSQL. They do not need `mise run db:up`. Compose PostgreSQL stays for running the app, `laravel migrate`, and local development.

GitHub Actions' `go` job drops the `postgres` service and the `DATABASE_URL` env on `go test ./...`. The runner already has Docker. `golangci-lint` still runs on that job.

Intention: the shared PostgreSQL was only there so tests had a server. Testcontainers replaces that for tests. The app still uses Compose.

### Docs and the testing skill follow the new test database

Update `docs/development.md` so prerequisites and the test command say that tests need Docker, start their own PostgreSQL, and run in parallel. Remove "Tests need PostgreSQL (`mise run db:up`)." Keep `mise run db:up` for the app.

Update `.agents/skills/testing-laravel-go-apps/SKILL.md` where it currently says to keep `RefreshDatabase` and that every test rolls back a transaction on a shared copy. For this project, `tests.New` gives each test a private migrated database and tests call `t.Parallel()`.

Update `tests/doc.go` and the godoc on `tests.New` so they describe the private database. Those comments must name `PLAN-0004`.

Intention: the next person or agent who runs or writes tests should not start Compose PostgreSQL or add `RefreshDatabase` back.

### Out of scope

- Changing application behavior
- Replacing Compose PostgreSQL for local development or production
- Running tests without Docker
- SQLite in-memory tests
- A second CI workflow file

## Implementation notes

Read Laravel for Go `testing.md` and `database.md` for the installed `go.laravel.com` version before changing `tests.New`. Read the Testcontainers Postgres module docs for `postgres.Run`, `BasicWaitStrategies`, and `ConnectionString`. Match existing Go style. Keep handlers and app code unchanged unless a test startup path still reads the development `DATABASE_URL`.

### Lint

In `.golangci.yml`, delete the `paralleltest` line from `linters.disable`. Do not add `ignore-missing` or `ignore-missing-subtests`.

### Dependencies

```sh
go get github.com/testcontainers/testcontainers-go/modules/postgres@v0.45.0
go mod tidy
```

Use `postgres:17-alpine`, matching `docker-compose.yml` and the old CI service.

### Test database helper

Put the container, template, create, and drop logic in the `tests` package, next to `tests.New`. `tests.New` is the only entry the feature tests use today. A `sync.Once` start is enough; the first `tests.New` (or the first test that needs a database) starts the container and builds the template.

`tests.New` should:

1. Call `t.Helper()`.
2. Create a private database from the template and register cleanup that drops it.
3. Pass `laraveltest.Env` with the existing testing overrides, plus `DATABASE_URL` for that private database and a small `DB_MAX_CONNECTIONS`.
4. Stop passing `laraveltest.RefreshDatabase`.
5. Return `laraveltest.New(tb, bootstrap.Options(), with...)`.

Quote database names in SQL. Connect to the server's administrative database (`postgres`) to create and drop databases. `CREATE DATABASE ... TEMPLATE` fails if anything is still connected to the template, so close the migration connection first.

If container start or template migration fails, fail the test with the error. Do not fall back to `.env` `DATABASE_URL`.

### Parallel and shared state

Add `t.Parallel()` everywhere `paralleltest` requires it. `var base` in `tests/feature/dismissals_test.go` is a read-only timestamp and may stay. Each test already builds its own `fakeGitHub` and `httptest.Server`. Keep that. Do not add package-level mutable fixtures.

`TestLockTimeoutKeepsAFailedSync` takes `cache.Lock`. Tests already set `CACHE_STORE` to `memory`, and each `tests.New` builds its own application, so that lock is not shared across tests.

### CI

In `.github/workflows/ci.yml`, remove the `services.postgres` block and the `DATABASE_URL` env on the test step. Leave `go test ./...` as the test command.

### Verification

- `golangci-lint run ./...` is clean, including `paralleltest`
- `go test ./...` passes with Compose PostgreSQL stopped, and with Docker running
- `gofmt -w .` if Go files change
- Confirm a test run does not need `DATABASE_URL` and does not write to the development `gitaway` database

The implementer should run `go test ./...` at least twice. The second run must still pass after the first run's containers are gone.

## TODO

- [ ] Enable `paralleltest` in `.golangci.yml` with default settings
- [ ] Add Testcontainers PostgreSQL and a per-test database helper in `tests`
- [ ] Change `tests.New` to use a private database and stop using `RefreshDatabase`
- [ ] Point any direct `laravel.New` tests away from the development `DATABASE_URL`
- [ ] Add `t.Parallel()` to every test and subtest
- [ ] Drop the CI Postgres service and `DATABASE_URL`
- [ ] Update `docs/development.md`, `tests/doc.go`, `tests.New` godoc, and the testing skill
- [ ] Run `golangci-lint run ./...` and `go test ./...` with Compose PostgreSQL stopped
