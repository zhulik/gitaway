# PLAN-0007 Notification and sync OpenTelemetry metrics

## Goal

Add OpenTelemetry metrics for current unread notifications and per-sync notification outcomes (`imported`, `updated`, `removed`, `dismissed`, `marked_done`), using the existing OTLP/HTTP export setup in `metrics/`.

## Decisions

1. **Unread notifications gauge (`gitaway.notifications.unread`) counts visible inbox rows (`models.Visible`).**
   - Intention: match the inbox count users actually see (triaged and not dismissed), rather than raw DB rows or untriaged items awaiting lookup.
   - Metric type: `Int64ObservableGauge` with unit `{notification}` so OTLP pushes reflect the live PostgreSQL count on every collection interval.
   - On DB query error, log a warning and omit the observation rather than reporting a false `0`.

2. **Sync notification counts use one `Int64Counter` (`gitaway.sync.notifications.count`) with an `outcome` attribute.**
   - Intention: follow OpenTelemetry conventions for related counts so dashboards and PromQL queries can either break down by `outcome` or sum across outcomes cleanly.
   - Unit: `{notification}`.
   - `outcome` values: `imported`, `updated`, `removed`, `dismissed`, `marked_done` — matching the five slices on `models.NotificationSyncDetails`.
   - Zero-count outcomes are skipped to avoid noisy zero increments on idle syncs.

3. **Record sync metrics in `SyncNotifications`'s `finish` step even when the sync fails.**
   - Intention: `state.Details` accumulates every notification imported, updated, removed, dismissed, or marked done as steps complete; recording in `finish` before branching on `originalErr` captures real work performed before a failure without double-counting across retries.
   - Skipped syncs (`state.Skipped == true`) return before `runFinish` and record nothing.

4. **Reuse the global OpenTelemetry `MeterProvider` and mirror `metrics/http.go` style.**
   - Intention: keep `metrics/` lean with zero new services or wiring layers. `bootstrap/app.go` already sets the global provider via `metrics.Start`; tests pass a manual `MeterProvider` directly into `metrics.NewSync` and `metrics.RegisterUnreadGauge`.

## Implementation Notes

- **Meter scope:** `"gitaway/notifications"` (parallel to `"gitaway/http"` in `metrics/http.go`).
- **`metrics/notifications.go` (new file):**
  - `RegisterUnreadGauge(provider metric.MeterProvider) (metric.Registration, error)`: registers `gitaway.notifications.unread` as an `Int64ObservableGauge` whose callback runs `model.Query[models.Notification]().Scope(models.Visible).Count(ctx)`. On error, log with `slog.WarnContext` and return `nil` without calling `observer.Observe`.
  - `Sync` struct with a `counts metric.Int64Counter` field.
  - `NewSync(provider metric.MeterProvider) (Sync, error)`: creates `gitaway.sync.notifications.count`.
  - `(s Sync) Record(ctx context.Context, details models.NotificationSyncDetails)`: adds counts for each non-zero slice in `details` with `attribute.String("outcome", ...)`.
- **`bootstrap/app.go`:**
  - In `registerMetrics`, call `metrics.RegisterUnreadGauge(provider)` and return a wrapped error if it fails.
  - No need to hold the registration separately unless cleanup is needed; `provider.Shutdown` handles teardown on exit.
- **`workflows/sync_notifications.go`:**
  - In `runFinish` (inside `run.Do("finish", ...)`), before the `if originalErr != nil` check, call `metrics.NewSync(otel.GetMeterProvider())` and `syncMetrics.Record(ctx, current.Details)`. If creating the instrument returns an error, log a warning and continue so finishing the sync record is never blocked.
  - Preserve existing `PLAN-0006` references in doc comments and append `PLAN-0007`.
- **`docs/architecture.md`:**
  - Update the Observability paragraph to mention `gitaway.notifications.unread` and `gitaway.sync.notifications.count` (with its `outcome` values).
- **Tests (`tests/feature/metrics_test.go`):**
  - Test `metrics.NewSync` + `Record` with `sdkmetric.NewManualReader()` verifying each non-zero `outcome` attribute and value, and that zero counts are omitted.
  - Test `metrics.RegisterUnreadGauge` against the test database verifying it observes only `models.Visible` notifications (excludes dismissed and untriaged rows).
- **Documentation comments:** Every function/type added or changed by this plan must reference `PLAN-0007` (keeping earlier plan ids like `PLAN-0006` where present).

## TODO

- [x] Add `metrics/notifications.go` with `RegisterUnreadGauge`, `Sync`, `NewSync`, and `(s Sync) Record`.
- [x] Register the unread notifications gauge in `bootstrap/app.go`.
- [x] Record sync outcome metrics in `workflows/sync_notifications.go`'s `runFinish` step.
- [x] Update `docs/architecture.md` Observability section.
- [x] Add feature tests in `tests/feature/metrics_test.go` for both new metrics.
- [x] Run `mise run test`, `golangci-lint run ./...`, and verify everything passes.
