---
status: current
system: system-page
requirements:
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-001
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-002
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-003
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-004
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-005
---

# Reliable storage cleanup design

## Boundary

System page owns this [contract](../requirements/storage-cleanup-reliability.md).
The design refines the [Go cache reclamation](go-cache-reclamation.md),
[Go cache retention](go-cache-retention.md), [storage controls](storage-controls.md)
and [temporary folder](storage-temporary-folders.md) designs. Where they
differ, this document applies. There is no new table, job kind, setting key,
permission or feature flag.

| Requirement                               | Section                      |
| ----------------------------------------- | ---------------------------- |
| `REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-001` | Detected cache               |
| `REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-002` | Cleanup passes               |
| `REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-003` | Results and review           |
| `REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-004` | Saving                       |
| `REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-005` | Temporary folder measurement |

## Detected cache

The [decision](../../../decisions/2026-12-31-detected-go-cache-default.md)
records why an ordinary save can select this one path.

### Detection

Extend `defaultGoCachePath` in `internal/system/storage/gocache`. Read, in order:

1. `GOCACHE` from the process environment.
2. `GOCACHE` from Go's user file. Its path is `GOENV`, or
   `os.UserConfigDir()/go/env`. `GOENV=off` skips it. Parse `KEY=VALUE` lines
   and ignore comments. Do not run the `go` command.
3. `os.UserCacheDir()/go-build`.

The first configured value wins. `off` or a relative value means no detected
cache, without falling through. An unreadable user file also means none, because
the effective value is unknown. Analysis uses the same function, so
`unmanaged_path` and the offer agree.

`Provider.DetectedCache(settings)` returns a path only when management is off,
`adopted_path` is empty, the Kandev cache has no valid ownership marker, the
folder exists, and the existing adoption path checks pass. Those checks reject
the filesystem root, links, non-folders and overlap with the trash folder.

### Contract

`Capabilities` gains the optional `detected_go_cache_path`. It is absent when
nothing is offered. `managed_go_cache_path` keeps its meaning.

`PATCH /api/v1/system/storage/settings` accepts the optional
`confirmations.detected_go_cache_path`. The web client sends it only when the
draft changes `adopted_path` to the offered path. The server then:

1. acquires the Go cache mutation gate, as adoption does;
2. loads the saved settings and runs detection again;
3. requires the confirmed path, the new `adopted_path` and the detected path to
   be equal, and `enabled` to be true;
4. saves all settings in one write through the existing validation.

A mismatch returns `409` with code `detected_go_cache_changed` and stores
nothing. Without this confirmation, a changed `adopted_path` keeps returning
`ErrAdoptionRequired`. `POST /storage/go-cache/adopt` and its typed `ADOPT`
stay for other paths. The settings catalog and MCP operations do not expose the
new confirmation. Authorization does not change.

### Draft

Turning the switch on writes the detected path and `enabled` to the draft.
Turning it off restores the saved `adopted_path`. **Use a separate Kandev cache**
clears the draft path, and **Use the detected cache** selects it again. The
draft reconciliation in `useStoragePolicyDraft` replaces `adopted_path` with
the server value after each refresh. It must keep a detected choice that the
operator has not saved while the offer is unchanged.

After `409`, reload the policy and keep the other draft fields. Show the path
that is offered now, or the Kandev path when there is none.

The path and its consequences appear directly under the switch, before Save.
They are visible text, not a tooltip. Manual adoption stays in Advanced options.

The separate cache choice exists only until a path is saved, because the server
rejects an unconfirmed change of a saved `adopted_path`. After a detected path
or a manual adoption is saved, the client reads the overview again. The earlier
measurement belongs to another folder, so its size and ownership must not decide
what Review offers.

## Cleanup passes

### Changed files

`cleanupSession.deleteCandidates` receives `errCleanupEntryChanged` when the
final check finds another identity, size, timestamp or a link at a planned
name. The file is not deleted. Count it, advance the cursor and continue. The
plan is a fixed list, so a skipped file can only reduce what is deleted. The
missing bytes stay in `selectionGoal`, which allows a later window or scan to
find other files.

`errCacheScanInvalidated` without that cause keeps its current meaning. A
replaced parent folder, mount difference or unavailable identity retires the
session. A changed root stops the cleanup.

### Continued manual cleanup

`Provider.CleanupExplicit` and `CleanupExplicitWithSettings` run a loop around
the existing locked pass. Scheduled entry points still run one pass and keep
`CleanupContinuationWithSettings`.

- Each pass keeps the 30 second and 100,000 entry limits. The loop has a limit
  of five minutes.
- Each pass acquires and releases the mutation gate, opens the root again and
  repeats the ownership checks.
- Before each later pass, reload the settings. Stop when the Go path, trigger
  or busy permission differs from the snapshot of the run.
- Continue only after an entry limit, a pass deadline or an invalidated scan,
  and only when the cursor advanced or bytes were removed.
- Start at most three new scans after invalidation. A new scan must prove the
  trigger again.
- Stop on cancellation, any other error, or a repeated lack of progress.

The loop runs inside the existing job and maintenance lease. Without the busy
permission, a new task can still cancel it. No timer or persisted state is
added.

### Result

Add bytes removed over all passes. `bytes_before` comes from the first complete
scan and `bytes_after` from the last complete measurement. Add these optional
fields to `CleanupResult`:

| Field                   | Meaning                                    |
| ----------------------- | ------------------------------------------ |
| `skipped_changed_count` | Files kept because they changed            |
| `hot_protected`         | Recently used files prevented the goal     |
| `can_continue`          | Another cleanup now is likely to free more |
| `passes`                | Number of passes                           |

`hot_entries_protected` and `cleanup_target_unmet` leave `errors`. They are
facts about a completed run, so the run succeeds. `can_continue` is true only
while eligible bytes are above the trigger, or unknown after work stopped at a
limit, and protection is not the only cause. The reason `cleanup_time_limit`
marks the five minute limit.

## Results and review

`storage-run-summary.ts` remains the single source for display outcomes. Extend
it for a completed job as well as a stored run, using the same provider result.

| Evidence                                       | Outcome    | Main text                                |
| ---------------------------------------------- | ---------- | ---------------------------------------- |
| No provider error                              | Succeeded  | Space freed                              |
| Stopped at a limit or by change, no real error | Incomplete | Space freed, and whether more can go     |
| Real error after useful work                   | Partial    | Space freed, some cleanup did not finish |
| Real error without useful work                 | Failed     | Nothing was removed, with the reason     |

The server's `can_continue` decides whether more can be cleaned. Changed or
recently used files that were kept are information and do not make a run
Incomplete by themselves. `cleanup_policy_changed`, `cleanup_no_progress` and
`cleanup_scan_restart_limit` are stops, so they are Incomplete with their own
explanation.

Old rows can contain the two retired issue codes and
`cache_scan_invalidated`. Map them to plain text and to the outcome above. A
row that freed space and only met changed files is Incomplete. Missing
`can_continue` in an old row means no Continue action. Unknown codes stay
failures and receive the general explanation.

### Review state

`cleanupJob.result` is retained when a job fails. `useStorageReview` derives
the outcome from it at once. A refreshed run with the same identity can replace
that outcome in any direction. A missing run never turns a known result into
Failed. When neither gives evidence, state that the result is not available yet
and link to History.

After an outcome exists, replace the scope list, estimates and deletion warning
with the result. The heading changes from **Review cleanup** to **Cleanup
result**. The freed size comes first, then the outcome, the remaining size with
its trigger, and the kept files. Only a real failure uses a warning color. When
Continue is available it is the primary action, beside View history and Close.

Continue calls the existing `runNow(["go_cache"])` after the
same permission, policy and option checks as the first submission. The earlier
confirmation covers the same scope and the same permanent deletion. A changed
policy or capability returns to the scope list for a new confirmation. History
opens the review with `go_cache` selected and never starts work itself.

`storage-review-options.ts` returns a typed estimate: `measured`,
`not_measured` or `no_estimate`. Selection rules do not change. One hint above
the list offers Analyze when any scope is not measured.

Desktop uses the existing dialog, phone the existing bottom drawer. Both share
the state above. Phone buttons have a 44px tap area and a 36px visible face.
Focus moves to the result heading, which is announced. History rows and the
drawer keep one scroll owner.

## Saving

`persistence_unavailable` is returned by middleware before a handler runs, so
the write did not happen and can be repeated. Move the existing private check
in `lib/api/temporary-read-error.ts` to an exported helper. In
`use-storage-maintenance.ts`, retry `save` and `adopt` only for that code, after
1, 2, 4 and 8 seconds. Do not use `isTemporaryReadError`, because a network
error or a plain `503` can follow a completed write.

Freeze the submitted settings for the sequence. Cancel it when the page unmounts.
Existing pending state prevents a second save. After the first retry, show
**Kandev is busy. Still saving...**. This message and the final failure appear in
the save bar beside Retry save, which stays in view on a phone. They are not
repeated in a toast or at the top of the page.

Apply `settings` from a successful response to the policy state first. Then
refresh capabilities without failing the save. The existing section error can
report a failed refresh.

## Temporary folder measurement

In `internal/system/storage/filescan`, add an option for tolerant callers that
ignores `fs.ErrNotExist` below the root. The temporary folder reader enables it.
Strict callers and a missing root keep their behavior.

Separate two counts that are one today:

- `excluded_count`: links, special files and other mounts. It does not change
  completeness.
- `skipped_count`: entries that could not be read. It makes the result partial.

Add `issues` to each root and to `system_temporary`. An issue has a stable
`code`, a `count` and at most ten sample paths. Codes are `permission_denied`
and `read_failed`. The existing `reason` still reports a deadline. Keep the
bounded `warnings` for older clients. Counts are complete, samples are not.

The overview row shows one localized sentence per code and a plural count. The
entry list adds its general partial sentence only when the root has no `issues`.
The expanded row grows with its Technical details.
Paths and raw messages go to Technical details. Without `issues`, a nonempty
`warnings` list gives the general sentence. The Docker rows use one localized
sentence when `docker_available` is false, with the raw text in details.

Use the shared `formatBytes` for entry sizes. Keep the existing sorting by raw
bytes and the existing totals.

## Localization and documentation

Every new text uses i18next with plural forms in all supported languages.
Update the help that says Kandev never cleans the default cache unless its path
is confirmed. Update `docs/public/operations.md` with the shipped behavior.

## Verification

The [plan](../../../plans/storage-cleanup-reliability/plan.md) assigns each
criterion. Cleanup tests use temporary folders and an injected clock, never the
host cache or `/tmp`.
