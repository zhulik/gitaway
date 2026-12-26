# Notification sync

Gitaway pulls unread GitHub notifications into PostgreSQL so the inbox can read them without calling GitHub. Opening the inbox page does not start a sync.

Related GitHub writes that are not the sync itself are `FlushGitHubWrites`, which runs every minute and after `GitHubWritesPending`. Done, flush, ignore, and merge are described in [architecture.md](architecture.md).

## Flow

```mermaid
flowchart TD
  Trigger[Scheduler every minute or Refresh]
  StartOnce[workflow.StartOnce notifications.sync]
  History[Create notification_syncs row]
  Skip{Finished within 10s and not Refresh?}
  DiscardSkip[Discard history row]
  Fetch[Head probe, catch-up, or full sweep]
  Viewer[Look up GitHub viewer]
  Triage[Triage new or changed threads]
  Cleanup{Scheduled full sync or run did work?}
  RunCleanup[Run enabled cleanup rules]
  MarkDone[Mark this run's dismissed rows done on GitHub]
  Empty{Incremental and no work?}
  DiscardEmpty[Discard history row]
  Finish[Mark history succeeded or failed]
  Broadcast[Announce inbox and sync-history changes]

  Trigger --> StartOnce --> History --> Skip
  Skip -->|yes| DiscardSkip --> Broadcast
  Skip -->|no| Fetch --> Viewer --> Triage --> Cleanup
  Cleanup -->|yes| RunCleanup --> MarkDone
  Cleanup -->|no| MarkDone
  MarkDone --> Empty
  Empty -->|yes| DiscardEmpty --> Broadcast
  Empty -->|no| Finish --> Broadcast
```

## Triggers

The scheduler starts `workflows.SyncNotifications` every minute via `workflow.StartOnce` using key `workflows.NotificationsSyncKey` (`"notifications.sync"`). Refresh (`POST /notifications/sync`) calls `workflow.StartOnce` with `workflows.SyncNotifications{Refresh: true}` and redirects back immediately; live updates (or polling) refresh the UI as the run progresses.

Each run runs as a Laravel durable workflow across cohesive single-try (`workflow.Tries(1)`) steps (`start`, `pull`, `viewer`, `triage`, `cleanup`, `mark_done`, `finish`). Deduplication is handled by `workflow.StartOnce` so only one unfinished run executes at a time without holding a worker waiting on a lock. If a step fails, the `notification_syncs` row is marked failed and the next minute's scheduled tick picks up fresh state. The scheduler also runs `workflow:recover` every 5 minutes and `workflow:prune` daily.

## Skip

Unless Refresh is set, a run discards its history row when another sync finished within 10 seconds.

## Full sweep or incremental catch-up

```mermaid
flowchart TD
  Start[Decide fetch mode]
  Refresh{Refresh?}
  First{No finished full sync?}
  Age{Last full sync older than 30 minutes?}
  Missing{Missing subject_url or pull-request draft?}
  Head[Head probe: newest thread and GitHub total]
  EmptyHead{GitHub head empty?}
  RemoveAll[Remove local notifications]
  Match{Newest thread matches local row?}
  CatchUp[Page until a known unchanged thread]
  Total{GitHub omitted the last-page total?}
  Count{Local count differs from GitHub total?}
  Sweep[Full sweep of unread pages]
  Done[Fetch finished]

  Start --> Refresh
  Refresh -->|yes| Sweep --> Done
  Refresh -->|no| First
  First -->|yes| Sweep
  First -->|no| Age
  Age -->|yes| Sweep
  Age -->|no| Missing
  Missing -->|yes| Sweep
  Missing -->|no| Head
  Head --> EmptyHead
  EmptyHead -->|yes| RemoveAll --> Done
  EmptyHead -->|no| Match
  Match -->|no| CatchUp --> Total
  Match -->|yes| Total
  Total -->|yes| Sweep
  Total -->|no| Count
  Count -->|yes| Sweep
  Count -->|no| Done
```

A full sweep pages unread GitHub notifications until the last page, upserts GitHub-owned columns, and removes local rows that were not seen.

An incremental run probes the head with `per_page=1`. If the newest thread is missing locally or its `updated_at` changed, or a local row is newer than that thread, the run pages forward until it hits a thread it already stored in the same state. If that catch-up reaches the end of GitHub's list, unseen local rows are removed. If GitHub omits the last-page total, or the local row count differs from GitHub's total, the run falls through to a full sweep.

When the GitHub head is empty, the incremental path removes every local notification. That is a removal, not a sweep.

Upserts write only GitHub-owned columns: reason, unread, subject title, type, URL, html URL, repository fields, private flag, and `github_updated_at`. New activity on a dismissed thread un-dismisses it and clears `triaged_at` so the row stays hidden until triage runs again.

## Viewer and triage

After the fetch, the sync looks up the GitHub viewer and caches it. A failed viewer lookup is logged and the sync continues.

Triage loads rows that are not dismissed and either have never been triaged, have new activity since `triaged_at`, or are pull requests still missing `draft`. Threads with no author are settled without a GitHub lookup. Other threads are looked up, up to 200 per run, four at a time. A subject GitHub will not show counts as looked up with no author. Lookups that fail for now wait for the next run.

A settled row stores author, subject state, and pull-request draft. The row is dismissed when the author is ignored, or when a merged or closed pull-request rule applies and the notification is not a direct request (`mention`, `team_mention`, `assign`, `review_requested`).

## Cleanup

Cleanup runs when the run is a scheduled full sync (including the first run, which has no previous full sync) or when the run imported, updated, removed, dismissed, or triaged work. A Refresh with no work skips cleanup.

Enabled settings then:

- Dismiss visible merged or closed pull requests that are not direct requests, and mark matching read GitHub threads done when the read-notifications rule is off.
- Mark read GitHub threads done, at most 100 writes per run, when that rule is on.

Read threads have no local row, so cleanup lists GitHub's inbox (`all=true`, `is_done=false`) to find them.

## Mark done, history, and broadcast

After cleanup, the sync marks this run's dismissed rows done on GitHub. A rate limit leaves the rest for `FlushGitHubWrites`. Successful marks delete the local row when it is still dismissed at the same `github_updated_at`.

If this run dismissed rows and dismissed rows remain, it dispatches `GitHubWritesPending`. If the inbox changed, it dispatches `NotificationsChanged`. History creates, updates, and deletes dispatch `NotificationSyncsChanged`.

An incremental run that imported, updated, removed, dismissed, and triaged nothing discards its history row. Other finished runs are marked `succeeded` or `failed`. History older than 7 days is pruned hourly.

## See also

- [architecture.md](architecture.md) — Done, flush, ignore, merge, and live updates
- [development.md](development.md) — running the scheduler, queue worker, and Reverb
- [TECH_DEBT.md](TECH_DEBT.md) — sync and write trade-offs
