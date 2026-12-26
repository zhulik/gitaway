# PLAN-0006 Refactor notification sync into a durable workflow

## Goal

Refactor the GitHub notifications sync process (`jobs.SyncNotifications`) into a Laravel for Go durable workflow (`workflows.SyncNotifications`) using `go.laravel.com/workflow`. Keep the existing `notification_syncs` history table, Syncs UI, `FlushGitHubWrites` job, and settings cleanup jobs intact while moving sync orchestration, deduplication, and step execution onto the workflow engine.

## Decisions and Intentions

1. **Async manual Refresh (`POST /notifications/sync`) via `workflow.StartOnce`**
   - **Decision:** Change `handlers/notificationsyncs.Store` to start `workflows.SyncNotifications{Refresh: true}` with `workflow.StartOnce(r, workflows.NotificationsSyncKey, ...)` and return `web.Back()` immediately instead of blocking with `queue.DispatchSync`.
   - **Intention:** Leverages durable workflow execution without holding an HTTP request open during a full GitHub sweep. Existing Reverb broadcasts (`NotificationSyncsChanged`, `NotificationsChanged`) and 5-minute/5-second polling already update the UI when work completes.

2. **Keep `notification_syncs` table and Syncs UI**
   - **Decision:** Workflow steps continue creating, updating, discarding, and finishing `models.NotificationSync` rows and dispatching `events.NotificationSyncsChanged`, leaving `/syncs`, `/syncs/{id}`, and the hourly 7-day history pruning unchanged.
   - **Intention:** Preserves the user-facing sync history (imported/updated/removed/dismissed/markedDone thread IDs, duration, status, errors) and minimizes churn unrelated to the workflow refactor.

3. **Replace `cache.Lock` with `workflow.StartOnce`**
   - **Decision:** Drop `cache.Lock("notifications:sync", ...)` and its 50-second wait loop. Both the scheduler and manual Refresh use the single key `workflows.NotificationsSyncKey = "notifications.sync"` via `workflow.StartOnce`.
   - **Intention:** Only one unfinished sync run exists at a time without tying up a queue worker waiting on a distributed lock. If a sync is already in flight when the scheduler ticks or Refresh is clicked, `StartOnce` returns `workflow.StartedExisting` and skips starting a duplicate.

4. **Single-try steps (`workflow.Tries(1)`)**
   - **Decision:** Every workflow step runs with `workflow.Tries(1)` and a step timeout (`workflow.Timeout(...)`). On failure, the workflow's `Failed` hook marks the `notification_syncs` row failed (if still `running`) and ends the run.
   - **Intention:** Matches current sync failure semantics: rather than retrying a failing sync inside the same run and blocking the `notifications.sync` unique key, the run finishes immediately and the next minute's scheduled tick picks up fresh state.

5. **Cohesive step granularity**
   - **Decision:** Split `SyncNotifications.Handle` into 7 durable steps:
     1. `start` — creates the `notification_syncs` row, checks the 10-second recent-sync skip (unless `Refresh`), determines `full` / `scheduledFull`, updates the row if `full` changed, and returns a JSON-serializable `syncState`.
     2. `pull` — performs head probe, incremental catch-up, or full sweep, persists progress onto `notification_syncs`, and returns updated `syncState` (`Swept`, `Changed`, `Details`).
     3. `viewer` — best-effort `actions.Viewer(ctx)` lookup (logs a warning on failure and continues).
     4. `triage` — looks up subjects for pending threads and settles them, persists progress, and returns updated `syncState` (`Changed`, `Dismissed`, `Triaged`, `Details`).
     5. `cleanup` — runs only when `scheduledFull || state.Worked()`; applies enabled cleanup rules (finished PRs, read threads), persists progress, and returns updated `syncState`.
     6. `mark_done` — marks this run's dismissed rows done on GitHub (stopping on rate limit so `FlushGitHubWrites` handles the rest), persists progress, and returns updated `syncState`.
     7. `finish` — dispatches `GitHubWritesPending` and `NotificationsChanged` if needed, discards empty incremental history rows, or marks the `notification_syncs` row `succeeded`.
   - **Intention:** Clear, replay-safe boundaries that map directly to the existing sync phases in `docs/sync.md`, make `workflow:show` readable, and let tests substitute or inspect individual steps.

6. **Keep `FlushGitHubWrites` and settings cleanup jobs in `jobs/`**
   - **Decision:** Do not convert `FlushGitHubWrites`, `DismissFinishedPullRequests`, or `DismissReadNotifications` into workflows. Move or export only the shared helper functions needed by `workflows/` (in `jobs/` or a small shared helper) without duplicating triage/cleanup/upsert logic.
   - **Intention:** Keeps the refactor strictly focused on `SyncNotifications`.

## Implementation Notes

- **Framework setup (`go.laravel.com@v0.4.0`):**
  - Add a new migration `database/migrations/2026_12_26_203500_create_workflow_tables.go` calling `workflow.CreateTables(ctx)` and register it in `database/migrations/migrations.go`.
  - Create `workflows/workflows.go` with `var All = []any{SyncNotifications{}}` and wire `Workflows: workflows.All` in `bootstrap/app.go`.
  - Give `SyncNotifications` a stable `WorkflowName() string` returning `"notifications.sync"`.
  - Export `const NotificationsSyncKey = "notifications.sync"` in `workflows/`.
- **Scheduling (`commands/schedule.go`):**
  - Replace `s.Job(jobs.SyncNotifications{})...` with `s.Call("notifications-sync", func(ctx context.Context) error { _, err := workflow.StartOnce(ctx, workflows.NotificationsSyncKey, workflows.SyncNotifications{}); return err }).EveryMinute()`.
  - Add `s.Command("workflow:recover").EveryFiveMinutes()` and `s.Command("workflow:prune").Daily()`.
- **Shared sync helpers (`jobs/`):**
  - Keep `jobs/sync_history.go`, `jobs/triage.go`, `jobs/cleanup.go`, `jobs/notifications.go`, `jobs/dismiss_finished_pull_requests.go`, `jobs/dismiss_read_notifications.go`, and `jobs/flush_github_writes.go` working for the remaining jobs.
  - Extract or export the cohesive helpers (`StartSync`, `RecentSyncFinished`, `LastFullSync`, `SaveSync`, `FinishSync`, `DiscardSync`, `ShortError`, `ToNotificationModels`, `SyncedColumns`, `LookUpSubjects`, `LoadTriageRules`, `DismissesPullRequest`, `SubjectState`, `RunCleanup`, `CleanupSink`, etc.) so `workflows/sync_notifications.go` calls them directly with no duplicated logic.
  - Remove `SyncNotifications` from `jobs/jobs.go` and remove `jobs/sync_notifications.go` (moving its `syncer` logic into `workflows/sync_notifications.go`).
  - Note: Check `models.NotificationSync` fields and `db.JSON` handling when passing `syncState` across steps—keep `syncState` a plain JSON-tagged struct carrying `RecordID`, `Full`, `ScheduledFull`, `Skipped`, `Swept`, `Changed`, `Dismissed`, `Triaged`, and `Details`.
- **`Failed` hook:**
  - `func (w SyncNotifications) Failed(ctx context.Context, err error) error`: load the most recent running `notification_syncs` row (or skip if none / already finished) — better yet, in `start`, persist `record.ID` via `run.SetAttribute("sync_id", strconv.FormatInt(record.ID, 10))` or mark failed inside each step before returning the error. Marking the `notification_syncs` row failed right inside the failing step (or via a helper before returning the error) is completely deterministic and avoids guessing which row belonged to the run in `Failed`. Wait: `Failed` receives `ctx` and `err` without `run`, so failing the row inside the step helper (and keeping `Failed` empty or omitted) guarantees the exact `record.ID` is updated and matches the existing behavior where `record` is marked `SyncFailed` with `shortError(err)`.
- **Error on `mark_done` / `finish` / `cleanup`:**
  - Preserve existing behavior: if `pull`, `triage`, or `cleanup` fails, still attempt `markDismissedDone` and `announce`? Or if each step fails independently with `Tries(1)`, record the failure on `notification_syncs` immediately and return the error. Actually, in `Handle`, if `pull`, `triage`, or `cleanup` returns a step error, we can still run `mark_done` and `finish` (with `announce`) before returning the original error — wait, `workflow.StepFailedError` is deterministic across replays! So checking `syncErr` and running `mark_done` + `announce` if `recordID != 0` preserves the exact existing behavior (marking any dismissed rows from triage done even if cleanup failed, and broadcasting changes).
  - Step timeouts: use `workflow.Timeout(syncTimeout)` (50s) on `pull`, `triage`, `cleanup`, `mark_done`, and shorter/same on `start`, `viewer`, `finish`.
- **Handlers (`handlers/notificationsyncs/notificationsyncs.go`):**
  - Replace `queue.DispatchSync(r, jobs.SyncNotifications{Refresh: true})` with `workflow.StartOnce(r, workflows.NotificationsSyncKey, workflows.SyncNotifications{Refresh: true})`.
- **Tests:**
  - Update existing feature tests that called `client.Attempt(jobs.SyncNotifications{})` or `jobs.SyncNotifications{Refresh: true}` to use `workflowtest.Start(client, workflows.SyncNotifications{...})` (checking `AssertCompleted()` / `AssertFailed()`):
    - `tests/feature/notification_syncs_test.go` (replace the `cache.Lock` test with a `StartOnce` deduplication test, and update `JobOptions` test to check `WorkflowName`/step behavior)
    - `tests/feature/notifications_sync_test.go`
    - `tests/feature/notifications_sync_job_test.go`
    - `tests/feature/triage_test.go`
    - `tests/feature/read_notifications_test.go`
    - `tests/feature/dismissals_test.go`
    - `tests/feature/github_token_test.go`
  - Add a test in `tests/feature/notifications_sync_test.go` (or `notification_syncs_test.go`) confirming `POST /notifications/sync` starts `workflows.SyncNotifications{Refresh: true}` via `workflowtest.New(client)` and redirects back immediately.
- **Documentation:**
  - Update `docs/sync.md`, `docs/architecture.md`, and `docs/TECH_DEBT.md` to reflect the workflow (`workflows.SyncNotifications`, `workflow.StartOnce`, `workflow:recover`, `workflow:prune`, async Refresh).
- **Plan citation comments:**
  - Add `PLAN-0006` in doc comments on new/changed code (preserving any existing plan IDs like `PLAN-0001`, `PLAN-0003`, `PLAN-0005`).

## TODO

- [x] Add `workflow.CreateTables` migration and register it in `database/migrations/migrations.go`.
- [x] Export shared sync/triage/cleanup/history helpers from `jobs/` without duplicating logic.
- [x] Create `workflows/workflows.go` and `workflows/sync_notifications.go` with cohesive single-try steps (`start`, `pull`, `viewer`, `triage`, `cleanup`, `mark_done`, `finish`).
- [x] Remove `jobs/sync_notifications.go` and remove `SyncNotifications{}` from `jobs/jobs.go`.
- [x] Wire `Workflows: workflows.All` in `bootstrap/app.go`.
- [x] Update `commands/schedule.go` to start `workflows.SyncNotifications` via `workflow.StartOnce` every minute, and schedule `workflow:recover` (every 5 minutes) and `workflow:prune` (daily).
- [x] Update `handlers/notificationsyncs.Store` to start `workflows.SyncNotifications{Refresh: true}` asynchronously via `workflow.StartOnce`.
- [x] Update existing sync/triage/dismissal/read-notification feature tests to run `workflows.SyncNotifications` via `workflowtest`, replace lock test with `StartOnce` deduplication test, and add async Refresh handler test.
- [x] Update `docs/sync.md`, `docs/architecture.md`, and `docs/TECH_DEBT.md`.
- [x] Run `gofmt -w .`, `golangci-lint run ./...`, and `mise run test` and verify everything passes.
