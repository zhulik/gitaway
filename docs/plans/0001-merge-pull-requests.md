# PLAN-0001 Merge pull requests from the notification list

## Goal

Add a **Merge** action to the Gitaway inbox so a pull request can be merged on GitHub without leaving the notification list. Merge sits with the existing Done and Ignore actions, appears only for pull requests that can actually be merged, and works for a single row or a batch. A successful merge removes every inbox notification for that pull request. A failed merge leaves those notifications in place and shows the existing red error banner.

## Decisions

### Merge uses a merge commit

GitHub's merge API requires a method. The user chose a merge commit (`merge_method: "merge"`). The action always sends that method. Gitaway does not offer squash, rebase, or a per-repository default, and it does not let the user pick a method in the confirm dialog.

Intention: one predictable merge style, matching the user's request.

### Merge is available for every open, non-draft pull request notification

The original request was that any repository notification whose subject is a pull request should offer Merge, whatever the reason: opened, pushed, commented, review requested, mentioned, and so on. The user later confirmed the rule is **open**, not "waiting for review".

Merge is shown only when all of these are true:

- `subjectType` is `PullRequest`
- `subjectState` is `open`
- the pull request is not a draft
- the row has a subject URL, so Gitaway can identify the pull request

Closed and already merged pull requests do not get Merge. Drafts do not get Merge, because drafts are not supposed to be merged.

The same preconditions apply to a single row and to a batch. The bulk **Merge** button appears only when every selected notification meets those preconditions. A mixed selection (an issue, a closed PR, a draft, or a PR whose state is still unknown) hides the button.

Intention: the button is only offered when Gitaway already believes the merge is allowed. GitHub can still refuse later (conflicts, failing checks, missing permission).

### Draft and open state are stored on the notification

The inbox already stores `subjectState` (`open`, `closed`, `merged`). It does not store whether a pull request is a draft. GitHub's pull request payload includes `draft`, so triage will save it.

Add a nullable `draft` column on `notifications`:

- `null` means unknown
- `true` / `false` are the looked-up values

The UI treats Merge as available only when `draft` is `false`. Unknown draft hides Merge, so a draft cannot be merged just because the column is empty.

Existing pull request rows were triaged before this column existed. Those rows must be looked up again. Treat a pull request with a subject URL and a null `draft` as awaiting triage, the same way rows that miss `subject_url` already force a fuller sync. After the next sync or Refresh, open non-draft PRs gain Merge.

Intention: the list can hide Merge without calling GitHub on every page load, and old rows catch up through the existing triage path.

### Confirm before merging

Ignore already asks first. Merge is harder to undo, so both a single Merge and a batch Merge open the existing confirm dialog.

Single confirm copy names the pull request title and repository, and says Gitaway will merge with a merge commit and mark every notification for that pull request as done.

Batch confirm copy lists the distinct pull requests (title and repository), not every notification row, and says the same thing.

The confirm button label is **Merge**. Reuse `ConfirmDialog`. Its confirm button is currently rose because Ignore is destructive; keep that shared dialog rather than adding a second one.

Intention: a merge is an explicit, confirmed GitHub write.

### After confirm, matching notifications disappear

When the user confirms, the inbox hides every visible notification for each pull request being merged, using the same optimistic removal already used by Done and Ignore. If the request fails, Inertia restores the rows.

On the server, a successful GitHub merge dismisses every notification whose subject is that same pull request, including mentions and review requests. Matching uses the stored subject URL (and repository as a safety check). Dismissal uses the existing `actions.Dismiss` path, so the rows hide immediately and `FlushGitHubWrites` later marks those threads done on GitHub.

The existing "delete notifications about merged PRs" setting is unchanged. That setting still skips direct requests. An explicit Merge always dismisses every notification for that pull request, because the user asked for that.

Intention: after a merge, the inbox should not keep leftover threads for a pull request that is already merged.

### Merge talks to GitHub during the request

Done hides rows first and writes to GitHub later. Ignore repositories already calls GitHub inside the request, one write per second.

Merge follows Ignore: the handler calls GitHub before dismissing. Gitaway must know the merge succeeded before it hides the threads for good. The GitHub client already serializes writes with a one-second pause.

Before merging, the action fetches the pull request again and refuses if it is no longer open, is a draft, or cannot be identified. That covers a stale list.

Intention: a refused merge must not mark the notifications done.

### A failed merge leaves the pull request in the list

GitHub does not send a new inbox notification when a merge is refused. Gitaway flashes an error on the existing banner in `AppLayout`. The notifications stay visible.

The flash names the pull request (`repository` and title) and says it could not be merged. Keep the wording short and specific enough to tell which one failed in a batch.

If GitHub reports that the pull request is already merged, treat that as success and dismiss its notifications. The user's goal is already true.

Intention: the list stays honest. A failed merge is visible as an error, and the row is still there to retry or open on GitHub.

### Batch merge stops at the first failure

Batch Merge walks the distinct pull requests from the selected notifications, in the order those notifications appear in the request. Duplicate notifications for the same pull request count as one merge.

If one merge fails, Gitaway stops. Pull requests already merged in that batch stay merged, and their notifications stay dismissed. The failed pull request and any later ones stay in the list. The error banner describes the failure that stopped the batch.

Intention: the user asked to stop, not to keep going after a refusal.

### Handler shape follows the app's resource convention

Merge is not a CRUD verb on notifications. Add `handlers/pullrequestmerges` with `Store`, and `POST /pull-request-merges`, next to the existing ignore routes.

The body is `{ "notificationIds": ["..."] }`, the same shape as ignore-repositories. One id is a single-row merge. Several ids are a batch.

The action lives in `actions/`, grouped with the other GitHub inbox writes.

Intention: keep handlers lean and match `ignoredrepositories` / `ignoredauthors`.

### Token and README

Merging a pull request needs write access to the repository. The README currently asks for a classic token with the `notifications` scope, and mentions `repo` only for private-repo authors and merged-PR cleanup. Update it: Merge needs `repo` (or equivalent write access). Without that, GitHub refuses the merge and the error banner explains that the pull request could not be merged.

Intention: the documented token matches what the new action actually does.

### Out of scope

- Choosing squash or rebase
- Editing the merge commit title or message (GitHub's defaults)
- Deleting the head branch after merge
- Checking mergeability, required reviews, or CI in the UI before showing Merge
- Auto-merge, merge queues, or updating the branch first
- Changing the automatic "dismiss merged PRs" setting

## Implementation notes

Follow the project skills: `writing-laravel-go-apps`, `database-and-models`, `validation-and-input`, `inertia-frontend`, and `testing-laravel-go-apps`. Read the installed Laravel for Go docs before using a framework API. Match sibling files.

### Data and triage

1. Add a forward migration `add_draft_to_notifications_table` with a nullable boolean `draft`. Register it in `database/migrations/migrations.go`. Do not edit old migrations.
2. Add `Draft *bool` (`json:"draft"`) to `models.Notification`.
3. Extend `github.Subject` and `subjectPayload` with `Draft bool` from the pull request JSON field `draft`. Issues and other subjects leave it false.
4. In `jobs/triage.go` `settle`, write `draft` for pull requests (`true`/`false`). For non-pull-request subjects, leave `draft` null.
5. Make pull requests with a subject URL and a null `draft` awaiting triage, so existing inbox rows are looked up again. Keep the current `AwaitingTriage` meaning for everything else; compose a new named scope if that keeps the query readable. If missing draft values should also force a fuller sync, follow the existing `missesSubjectURLs` pattern.
6. Pass `draft` through to the Inertia notification payload and to `resources/js/types/notification.ts`.

### GitHub client

Add `MergePullRequest` on `github.Client`:

- Parse owner, repo, and number from the stored subject URL (`.../repos/{owner}/{repo}/pulls/{number}`). Do not send the token to a host named by the notification; request only the path, as `Subject` already does.
- `PUT /repos/{owner}/{repo}/pulls/{number}/merge` with `merge_method: "merge"`.
- Use the existing `write` helper so merges share the one-second pause.
- Surface GitHub's error. Map "already merged" to success if GitHub reports that clearly; otherwise a 405/409 stays a failure.
- Treat the merge as successful only when GitHub's response says `merged: true`. A 2xx body with `merged` false or missing is a failure.

Also add a small lookup used at merge time (reuse `Subject` if it already returns state, merged, and draft).

Extend `tests/feature/github_fake_test.go`:

- `fakeThread` can be a draft
- subject JSON includes `draft`
- `PUT .../pulls/{n}/merge` records the call, can succeed, fail, or report already merged

### Action and handler

`actions.MergePullRequests(ctx, notificationIDs)`:

1. Load the visible notifications for those ids.
2. Reject the request if any loaded row fails the merge preconditions (not a PR, not open, draft or unknown draft, missing subject URL). The UI should not send those, but the server still checks.
3. Collapse rows to distinct pull requests by subject URL.
4. For each pull request, in order: re-fetch from GitHub, refuse if it is not open or is a draft, call `MergePullRequest`, re-fetch again, and dismiss every notification with that subject URL only when GitHub reports the pull request merged.
5. Stop at the first failure. Announce dismissal if anything was dismissed.
6. Return a typed error that includes the pull request repository and title so the handler can flash it.

`handlers/pullrequestmerges.Store`:

- Validate `notificationIds` as required, max 5000, each id required.
- Call the action with `broadcast.ToOthers(r)`, like the other inbox writes.
- On failure, `laravel.Report` when it is unexpected, flash the error, and `web.Back()`.
- On success, `web.Back()`.

Register `POST /pull-request-merges` in `routes/web.go`.

Add a model scope if dismissing by subject URL is reused; otherwise a direct `WhereEq("subject_url", ...)` in the action is enough for a single call site. Prefer a named scope if the same constraint appears in tests and the action.

### Frontend

- `NotificationMenu`: add **Merge** next to **Done** when the row is mergeable. Pass `onMerge` from the row.
- `NotificationRow`: accept `onMerge` and whether Merge is allowed.
- `BulkActionBar`: add **Merge** when the parent says the current selection is mergeable. Keep Done and Ignore repositories as they are.
- `Notifications/Index.tsx`:
  - `canMerge(notification)` implements the shared preconditions.
  - Single Merge and batch Merge set a confirmation, then on confirm `POST /pull-request-merges` with the selected ids.
  - Optimistic removal hides every listed notification whose `htmlUrl` (or another stable PR identity already on the client) matches a pull request being merged. Prefer sending notification ids and letting the server dismiss by subject URL; the client should still hide sibling rows for the same PR so the list does not flash leftovers. `htmlUrl` is already on the notification and identifies the PR page.
  - Include the confirm dialog in `useSelection`'s escape-disabled flag, as the other confirmations already do.
- Confirm dialog title: `Merge this pull request?` or `Merge these pull requests?`.

A repository filter page (`/repositories/{owner}/{repo}`) uses the same Index page, so Merge appears there too.

### Tests

Add `tests/feature/pull_request_merges_test.go` (HTTP feature tests, fake GitHub):

- Merging an open non-draft PR calls GitHub merge with `merge`, dismisses every notification for that subject URL, and leaves other notifications visible.
- Merge is rejected (validation or flash, matching how the handler reports it) for an issue, a closed PR, a merged PR, a draft, and a row with unknown draft.
- A GitHub merge failure leaves the notifications visible and flashes an error.
- Already merged on GitHub dismisses the notifications.
- Batch merge of two open PRs merges both.
- Batch merge stops at the first GitHub failure: the first PR is dismissed, the failed one and any later one stay.
- Batch with two notifications for the same PR merges once.
- Empty `notificationIds` is invalid.
- Triage stores `draft` from the fake subject payload.
- A pull request row with null `draft` is triaged again.

Update the fake GitHub subject helper and any triage tests that assert the subject JSON shape if needed.

Do not test GitHub or the framework. Test Gitaway's behavior.

### Verification

- `gofmt -w .`
- `go vet ./...`
- `go test ./...` (needs built assets: `npm run build` if the suite requires them)
- `npm run types:check`
- `npm run check`
- Browser smoke test on the running app: open PR shows Merge; issue, draft, closed, and merged do not; confirm dialog; successful merge removes sibling notifications for that PR; batch Merge only when every selected row is mergeable; a failed merge keeps the row and shows the banner. Check `/` and a repository filter. Check a narrow viewport if the bulk bar wraps.

If the local token cannot merge, still verify the UI preconditions and the confirm dialog, and say that a live merge was not exercised.

### Docs

Update `README.md` so Merge is listed with the other GitHub writes, and so the token note says Merge needs repository write access.

## TODO

- [x] Add nullable `draft` on notifications, model field, factory default, and triage backfill for existing PR rows
- [x] Read and store `draft` from GitHub subject lookups
- [x] Add GitHub merge (and merge-time re-check) on the client, with fake coverage
- [x] Add `actions.MergePullRequests`, `handlers/pullrequestmerges.Store`, and `POST /pull-request-merges`
- [x] Add Merge to the row menu, bulk bar, and confirm dialog, with shared open/non-draft preconditions
- [x] Dismiss every notification for a merged PR; on failure keep the rows and flash an error; batch stops at the first failure
- [x] Feature tests for success, preconditions, failure, already merged, and batch stop
- [x] Update README token and feature notes
- [x] Format, vet, test, typecheck, lint, and browser-smoke the inbox
