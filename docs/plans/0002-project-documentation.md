# PLAN-0002 Add project documentation and documentation rules

## Goal

Give Gitaway a small, navigable documentation set that humans and agents can use without guessing. After this plan:

- `docs/architecture.md` describes Gitaway-specific layout and main processes.
- `docs/development.md` describes how to run, test, and change the project, including a short `/doit` guide.
- `docs/sync.md` describes the notification sync with a mermaid diagram and a walkthrough.
- `docs/TECH_DEBT.md` holds the current tech-debt notes.
- Root `README.md` is a short product page and the docs index.
- `AGENTS.md` holds the documentation rules and points at these files.
- `CONTRIBUTING.md` is gone. Contribution and local work live in `docs/development.md`.

This plan changes documentation and agent navigation. Application behavior stays the same.

## Decisions

### Documentation rules live in `AGENTS.md`

The user chose `AGENTS.md` as the home for the new rules. Agents already load that file on every turn.

Add a **Documentation** section with these rules:

- `docs/` must be updated along with code. A change that alters layout, a main process, sync, local setup, commands, or a documented limitation also updates the matching doc in the same change.
- `docs/`, `README.md`, `docs/plans/`, `AGENTS.md`, and `.agents/skills/` may refer to each other. Cross-links are encouraged so an agent can move from a rule to the page that explains it.
- Add a mermaid diagram when it makes a process easier to understand, as `docs/sync.md` does for sync.

Intention: the rules sit where agents already look, and later code changes keep the docs honest.

### `docs/architecture.md` covers Gitaway only

`docs/architecture.md` describes Gitaway's code layout, runtime processes, and the links a reader needs next. It skips Laravel for Go conventions such as generic handler verbs, framework folder meanings, and framework APIs. Those stay in the installed Laravel for Go docs and in the existing skills.

The page links to the Laravel for Go documentation (`https://laravel.com/go/docs`) and to the `writing-laravel-go-apps` skill for framework layout.

It includes:

- A short overview of what Gitaway is and how the running processes fit together.
- A mermaid overview of the main runtime pieces: browser, HTTP app, queue worker, scheduler, Reverb, PostgreSQL, and GitHub.
- Gitaway-specific packages and what they own: `actions/`, `github/`, `basicauth/`, `jobs/`, `events/`, `listeners/`, `handlers/`, `models/`, `resources/js/`.
- The main processes at a high level: inbox reads, sync (link to `docs/sync.md`), triage, Done and GitHub flush, ignore repository, ignore author, merge, settings cleanup, live updates, optional Basic Auth.
- Inbox URL rules already stated in `AGENTS.md`: `/` is the full inbox, `/repositories/{owner}/{repo}` filters, `sort` and `dir` default to `count` + `desc` and that default is omitted from the query string.
- Links to `docs/sync.md`, `docs/development.md`, `docs/TECH_DEBT.md`, `docs/plans/`, `README.md`, and `AGENTS.md`.

Intention: one Gitaway architecture page, with framework details reached through a link.

### `AGENTS.md` points at architecture for layout

Replace the current **Project Layout** list in `AGENTS.md` with a short pointer to `docs/architecture.md` for Gitaway layout and to the Laravel for Go docs / `writing-laravel-go-apps` skill for framework layout.

Keep **Commands**, **Conventions**, and **Skills**. Commands stay in `AGENTS.md` because that file is always-applied agent guidance. `docs/development.md` also lists the human-facing commands. Both lists must stay aligned.

Keep the existing plan-comment convention and the note that `PLAN-0001` is `docs/plans/0001-merge-pull-requests.md`.

Intention: agents still get commands and conventions immediately, and Gitaway layout has one owner.

### `docs/development.md` is the day-to-day guide

`docs/development.md` is what a human or agent reads to find out how to work on the project. It covers:

- Prerequisites: Docker, mise, classic GitHub token, token scopes (`notifications`, and `repo` for merge / private-repo authors / merged-PR cleanup).
- First-time setup: `mise install`, `npm install`, `.env`, `GITHUB_TOKEN`, `laravel key:generate`, `mise run db:up`, `mise run migrate`, `mise run dev`.
- The five `mise run dev` processes and why each one is needed.
- Tests, vet, format, frontend typecheck, lint, and asset build. Tests need built assets (`npm run build` first), matching the current README.
- Optional Basic Auth: both env vars or neither; HTTPS and same-host Reverb when exposing the app.
- The safety note that Done, Merge, and Ignore change the real GitHub account, and that the instance is personal and single-user.
- How to change the project: read `AGENTS.md`, load the matching skill, update `docs/` with the code, use `/doit` when that workflow is requested.
- A **short** `/doit` guide: invoke `/doit`, answer questions, review the draft in `docs/drafts/`, approve explicitly, review the implementation, approve again so the plan is archived under `docs/plans/` and committed. Link to `.agents/skills/doit/SKILL.md` as the full workflow. Do not copy the skill into this page.

Link from this page to `docs/architecture.md`, `docs/sync.md`, `docs/TECH_DEBT.md`, `docs/plans/`, `README.md`, `AGENTS.md`, and the doit skill.

Intention: local setup and the change process live in one development page. The skill remains the executable `/doit` source of truth.

### `docs/sync.md` has a diagram and a walkthrough

`docs/sync.md` describes how Gitaway pulls GitHub notifications into the inbox. It contains a mermaid diagram of that process and a prose walkthrough of the same flow.

The implementer must read the current code and describe what it actually does. The walkthrough covers at least:

- Triggers: the scheduler runs `jobs.SyncNotifications` every minute; Refresh (`POST /notifications/sync`) runs `SyncNotifications{Refresh: true}` synchronously.
- Opening the inbox page does not start a sync.
- Sync lock `notifications:sync`, history row in `notification_syncs`, skip when a sync finished within 10 seconds unless Refresh is set.
- Full sweep versus incremental catch-up: Refresh, first run, last full sync older than 30 minutes, missing `subject_url`, missing pull-request `draft`, GitHub omitting the last-page total, and local count differing from GitHub's total. An empty GitHub head on the incremental path removes every local notification; it does not start a full sweep.
- Head probe, paging, upsert of GitHub-owned columns, un-dismiss on new activity, removal of threads that left the GitHub inbox.
- Viewer lookup, triage (including ignored authors and merged/closed pull-request rules), cleanup when the run is a scheduled full sync or the run imported, updated, removed, dismissed, or triaged work. A scheduled full sync is a last finished full sync older than 30 minutes, including the first run. A Refresh with no work skips cleanup.
- Marking dismissed rows done on GitHub during the sync when this run dismissed them, then announcing inbox and sync-history changes.
- Empty incremental runs discard their history row. History older than 7 days is pruned hourly.
- Related writes that are not the sync itself: `FlushGitHubWrites` every minute and after `GitHubWritesPending`. Link to `docs/architecture.md` for Done, flush, ignore, and merge.

Use names and outcomes from the code. Keep the page high-level enough to follow without pasting function bodies.

Intention: sync is the process the user named as needing a diagram, with prose so the diagram is not the only explanation.

### No `docs/README.md`; root `README.md` is the index

Do not add `docs/README.md`. Root `README.md` is the landing page and the docs index.

`README.md` keeps only what does not belong in `docs/`:

- Project name and a short description of Gitaway.
- A Documentation section linking to `docs/architecture.md`, `docs/development.md`, `docs/sync.md`, `docs/TECH_DEBT.md`, and `docs/plans/`.
- A License section linking to `LICENSE.md`.

Move setup, token scopes, the five-process table, tests, Basic Auth, and the GitHub-write safety notes into `docs/development.md`. Remove the Laravel starter sections (About Laravel, Learning Laravel, Contributing, Code of Conduct, Security Vulnerabilities) and the Laravel logo. Remove the `CONTRIBUTING.md` link.

Intention: a clone of the repo shows what Gitaway is and where to read more. Setup lives with the rest of development.

### Remove `CONTRIBUTING.md`

Delete `CONTRIBUTING.md`. It is the Laravel starter contribution guide and does not match this project. `docs/development.md` is the page for working on Gitaway.

Intention: one development guide.

### Move `TECH_DEBT.md` to `docs/TECH_DEBT.md`

Move the file with `git mv` if git is tracking it, otherwise move it on disk. Keep the current content. Update the self-reference if the moved file still says `TECH_DEBT.md` in a way that implies the old path. Link to it from `README.md`, `docs/architecture.md`, and `docs/development.md`.

Intention: project docs live under `docs/`, and the index still finds the known shortcuts.

### Skills link to the new docs

Add short links, without rewriting the skills:

- `.agents/skills/doit/SKILL.md` → `docs/development.md` for the human-readable `/doit` guide, and keep `docs/drafts/` and `docs/plans/` as they are.
- `.agents/skills/writing-laravel-go-apps/SKILL.md` → `docs/architecture.md` for Gitaway layout, and `AGENTS.md` for project conventions.
- `.agents/skills/queues-and-workflows/SKILL.md` → `docs/sync.md` and `docs/architecture.md` for Gitaway background work.
- `.agents/skills/testing-laravel-go-apps/SKILL.md` → `docs/development.md` for how to run tests.
- `.agents/skills/inertia-frontend/SKILL.md` → `docs/architecture.md` for Gitaway pages and inbox URLs.

Leave the other framework skills unchanged unless a one-line pointer is needed to stay consistent with the cross-link rule.

Intention: an agent that loads a skill can jump to the Gitaway page for that area.

### `CLAUDE.md` stays a pointer to `AGENTS.md`

Leave `CLAUDE.md` as `@AGENTS.md`.

Intention: Claude and other agents keep sharing one instruction file.

### `LICENSE.md` stays where it is

Do not move or edit `LICENSE.md`. `README.md` links to it.

Intention: the license is repository metadata, not a process doc.

### Plans stay where they are

Leave `docs/plans/0001-merge-pull-requests.md` unchanged. After this plan is approved and implemented, this draft is archived as `docs/plans/0002-project-documentation.md`.

The implemented docs follow the code on three sync details that the first draft stated less precisely: an empty GitHub head removes local notifications on the incremental path; cleanup also runs when a sync dismissed work; a scheduled full sync is based on the last finished full sync being older than 30 minutes, including the first run.

Intention: archived plans remain the record of earlier decisions.

### Out of scope

- Changing application behavior, routes, jobs, or UI.
- Resolving items in tech debt.
- Adding `docs/README.md`.
- Rewriting framework skills beyond the navigation links above.
- Editing `docs/plans/0001-merge-pull-requests.md`.
- Committing. The `/doit` workflow commits after the user approves the finished work.

## Implementation notes

Read the current files before writing. If the code and this plan disagree on a sync or architecture detail, follow the code and keep the plan's structure.

Write plain Markdown. Use mermaid fences that GitHub and common Markdown viewers render:

````markdown
```mermaid
flowchart TD
  ...
```
````

Prefer relative links (`docs/architecture.md` from the repo root, `architecture.md` from inside `docs/`).

### `docs/architecture.md`

Suggested shape:

1. Title and one-paragraph overview.
2. Link to Laravel for Go docs and `writing-laravel-go-apps`.
3. Mermaid overview of browser, app, queue, scheduler, Reverb, PostgreSQL, GitHub.
4. Gitaway packages and the frontend pages (`Notifications/Index`, `Syncs/Index`, `Syncs/Show`, `Settings/Edit`).
5. Main processes, each a short subsection with links.
6. Access model: no login page; optional Basic Auth; single `GITHUB_TOKEN`. Point at `docs/TECH_DEBT.md` for the multi-user gap.
7. Links to the other docs.

Describe Done as hide-now, mark-done-on-GitHub-later. Describe ignore repository as a GitHub write during the request. Describe ignore author as a local ignore plus later flush. Describe merge as a GitHub write during the request, then dismiss matching notifications. These distinctions are already in the code and in `TECH_DEBT.md`.

### `docs/development.md`

Move the accurate setup text from the current `README.md`. Add the `/doit` short guide and the "update docs with code" rule, with a link to `AGENTS.md`.

List the same commands `AGENTS.md` lists, plus the mise tasks from `mise.toml` that a developer actually runs (`db:up`, `db:down`, `migrate`, `dev`, `build`, `check`).

### `docs/sync.md`

Read at least:

- `jobs/sync_notifications.go`
- `jobs/sync_history.go`
- `jobs/triage.go`
- `jobs/cleanup.go`
- `jobs/flush_github_writes.go`
- `commands/schedule.go`
- `handlers/notificationsyncs/notificationsyncs.go`
- `models/notification_sync.go`
- `docs/TECH_DEBT.md` section 2, then describe current behavior rather than copying the debt list.

The mermaid diagram should show trigger → lock → skip or fetch → triage → optional cleanup → finish or discard history → broadcast. A second small diagram is allowed if incremental versus full sweep is clearer that way.

### `AGENTS.md`

Add the Documentation section. Point Project Layout at `docs/architecture.md`. Add the new docs to the Skills area only if that helps navigation; the skills themselves get the links.

`AGENTS.md` currently mentions notification URL rules. Those may stay, and `docs/architecture.md` should state them too so the architecture page stands alone.

### Skills

Add a short "Project docs" or equivalent paragraph near the top of each skill listed above. Do not change skill workflow steps except to add the link in `doit`.

### Verification

This is a documentation change. Confirm:

- `CONTRIBUTING.md` is gone.
- Root `TECH_DEBT.md` is gone and `docs/TECH_DEBT.md` exists.
- `README.md`, `AGENTS.md`, the three new docs, the moved tech-debt file, and the updated skills only link to paths that exist.
- No remaining links to `CONTRIBUTING.md` or root `TECH_DEBT.md`.
- Mermaid blocks are fenced and non-empty.

`go test ./...` is unnecessary for this docs-only change. Skip the browser smoke test. If a later edit touches code, run the usual project checks.

## TODO

- [x] Add documentation rules and architecture/development pointers to `AGENTS.md`
- [x] Write `docs/architecture.md` with Gitaway layout, process overview, mermaid diagram, and links
- [x] Write `docs/development.md` with setup, commands, tests, Basic Auth, and a short `/doit` guide
- [x] Write `docs/sync.md` with a mermaid diagram and a walkthrough of the current sync
- [x] Move `TECH_DEBT.md` to `docs/TECH_DEBT.md` and keep its content
- [x] Rewrite root `README.md` as the short product page and docs index
- [x] Delete `CONTRIBUTING.md`
- [x] Add doc links to `doit`, `writing-laravel-go-apps`, `queues-and-workflows`, `testing-laravel-go-apps`, and `inertia-frontend`
- [x] Check that every new link resolves and that no stale `CONTRIBUTING.md` or root `TECH_DEBT.md` references remain
