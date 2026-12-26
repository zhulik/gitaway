# Laravel for Go Application

This is a full-stack Laravel for Go application with an Inertia + React + TypeScript + Tailwind frontend.

Notifications views are identified by URL. `/` is the full inbox. A repository filter is `/repositories/{owner}/{repo}`. Sort uses `sort` (`name`, `updated`, `count`) and `dir` (`asc`, `desc`); the default `count` + `desc` is omitted from the query string.

## Project Layout

Gitaway layout, packages, and main processes are in [docs/architecture.md](docs/architecture.md). Framework layout and APIs are in the [Laravel for Go documentation](https://laravel.com/go/docs) and the `writing-laravel-go-apps` skill.

## Commands

- Run tests: `mise run test` (filter by name with `go test ./tests/feature -run Posts`). Tests need Docker, start their own PostgreSQL, and run in parallel.
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Lint Go: `golangci-lint run ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Define a struct and all of its methods in a single file. Do not split a struct's methods across multiple files.
- Documentation comments on code added or changed by a numbered plan must name that plan. Keep earlier plan ids when later work changes the same code. Example: `// Handle - does <this>, was implemented as part of PLAN-0034 and then refactored as part of PLAN-1234`.
- For the context and intentions behind code that names a plan, read the matching file under `docs/plans/`. `PLAN-0001` is `docs/plans/0001-merge-pull-requests.md`.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.
- Prefer reusable, composable model scopes for query constraints. Put each atomic filter on the model (`Dismissed`, `NotDismissed`, `Finished`) and compose them with `Scope` (`Visible` is `NotDismissed` + `Triaged`) instead of repeating `WhereNull` / `WhereEq` at call sites. When a constraint is reused, or is a named domain state, extract a scope rather than inlining the columns.
- Write scopes as generics (`func Dismissed[T any](q *model.Builder[T]) *model.Builder[T]`) so they are not tied to one model struct. Call sites can still pass the scope by name: `Scope(models.Dismissed)`.

## Documentation

- `docs/` must be updated along with code. A change that alters layout, a main process, sync, local setup, commands, or a documented limitation also updates the matching doc in the same change.
- `docs/`, `README.md`, `docs/plans/`, `AGENTS.md`, and `.agents/skills/` may refer to each other. Cross-links are encouraged so an agent can move from a rule to the page that explains it.
- Add a mermaid diagram when it makes a process easier to understand, as [docs/sync.md](docs/sync.md) does for sync.

Human-facing setup, commands, and the `/doit` guide live in [docs/development.md](docs/development.md). Known shortcuts live in [docs/TECH_DEBT.md](docs/TECH_DEBT.md).

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `ai-sdk` — AI agents, tools, structured output, streaming chat, conversations, embeddings, media generation, classification, and AI fakes.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.
- `doit` — Numbered plan, implementation, archive, and commit workflow. Use only when the user invokes `/doit`.
