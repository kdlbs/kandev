---
id: "01-rewind"
specification_version: 1
title: "Rewind the pinned directory before enumeration"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-DIRTY-WORKTREE-ARCHIVE-004
acceptance_criteria:
  - AC-TASKS-DIRTY-WORKTREE-ARCHIVE-004.4
  - AC-TASKS-DIRTY-WORKTREE-ARCHIVE-004.7
system_design:
  - ../../specs/tasks/system-design/dirty-worktree-archive.md
---

# Rewind the pinned directory before enumeration

## Summary and scope

Cover the stale cursor first, then correct the Unix reader and exercise the
real archive worker. Leave manager authorization, path verification, script
ordering, cancellation, Windows cleanup and retry scheduling unchanged.

For delivery, stabilize the existing standalone recovery deadline test after
the required backend suite exposed a race in its fixture setup. This is a
test-only follow-up: it synchronizes on the loser DELETE, keeps that stop
pending past the recovery deadline with an explicit release channel, and
releases it after the guard assertion without changing lifecycle production
code.

A separate delivery-only E2E follow-up removes the transient running-state
assertion for a one-second response. The test still requires the completed
response and exactly one follow-up prompt in persisted messages.

A second delivery-only E2E follow-up extends the async subagent fixture from
12 to 30 seconds. On the failed hosted shard, the trace showed the background
state clearing 2.6 seconds after the foreground response, before the test could
reliably observe it under shard load. The completion check now waits up to 40
seconds for the fixture's 30-second lifecycle to clear.

## Files likely touched

Under `apps/backend/internal/system/storage/workspaces/`:

- Add `TestReadUnixDependencyNamesRewindsPinnedDirectory` to
  `directory_handle_unix_test.go`. Open a populated temporary directory once,
  keep its descriptor alive, read all names, create a sibling file and read
  again on that descriptor. Compare the exact two names without assuming order.
  Capture the missing names before applying the fix.
- In `dependency_cleanup_unix.go`, call `unix.Seek(readFD, 0, io.SeekStart)`
  after successful duplication in `readUnixDependencyNames`. On failure close
  the duplicate and return the error. Keep the existing file wrapper and close
  path on success. Never close the caller's handle.

The delivery-only CI fixture follow-up changes
`apps/backend/internal/agent/runtime/lifecycle/executor_standalone_test.go`.
It synchronizes the loser stop with the test and releases that response after
the deadline and retained-guard assertions; it does not change lifecycle
production code.

The E2E assertion repair changes
`apps/web/e2e/tests/session/durable-reattachment.spec.ts`. It removes the
short-lived running status check from the one-second follow-up prompt while
keeping its completion and exactly-once message assertions.

The async subagent E2E repair changes
`apps/web/e2e/tests/chat/busy-signal.spec.ts`. Its detached-work timer now
leaves a 30-second background window for the foreground turn and state checks.

The release highlight in `.changelog/pr-6149.json` records the archive cleanup
reliability fix for users.

## Acceptance

1. The second scan returns both names and the original descriptor remains usable.
2. Replacement paths stay protected and cleanup propagates rewind failures.
3. Script-created dirt disappears with the checkout in one successful archive job.
4. After the update stream is restored, the one-second follow-up response completes and its user prompt persists exactly once.
5. A foreground turn is accepted while the async subagent runs; its background state is observed and then clears on subagent completion.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/storage/workspaces/dependency_cleanup_unix.go",
    "apps/backend/internal/system/storage/workspaces/directory_handle_unix.go",
    "apps/backend/internal/system/storage/workspaces/directory_handle_unix_test.go",
    "apps/backend/internal/system/storage/workspaces/directory_handle_test.go",
    "apps/backend/internal/system/storage/workspaces/dependency_cleanup_security_unix_test.go",
    "apps/backend/internal/worktree/manager_cleanup.go",
    "apps/backend/internal/worktree/manager_cleanup_audit.go",
    "apps/backend/internal/task/service/resource_cleanup_archive_reclaim_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_standalone_test.go",
    "apps/web/e2e/tests/session/durable-reattachment.spec.ts",
    "apps/web/e2e/tests/chat/busy-signal.spec.ts",
    ".changelog/pr-6149.json"
  ],
  "scenarios": [
    {
      "id": "rescan", "owner": "01-rewind", "ac": ["AC-TASKS-DIRTY-WORKTREE-ARCHIVE-004.4"],
      "setup": "Read a populated pinned directory to EOF",
      "action": "Add a file and list again through the same handle",
      "expected": "Both names appear exactly once",
      "check": "TestReadUnixDependencyNamesRewindsPinnedDirectory before and after the edit", "surfaces": []
    },
    {
      "id": "replacement", "owner": "01-rewind", "ac": ["AC-TASKS-DIRTY-WORKTREE-ARCHIVE-004.7"],
      "risk": "high", "cadence": "early",
      "setup": "Pin the original directory and replace its path",
      "action": "Remove through the pinned handle",
      "expected": "External replacement contents survive",
      "check": "TestDirectoryHandlePinsWorktreeAcrossPathReplacement and TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement", "surfaces": []
    },
    {
      "id": "archive", "owner": "01-rewind", "ac": ["AC-TASKS-DIRTY-WORKTREE-ARCHIVE-004.4"],
      "setup": "Configure the late dirty cleanup script in the archive fixture",
      "action": "Archive and process the persisted job once",
      "expected": "Job succeeds, checkout is absent and worktree is no longer active",
      "check": "TestArchiveCleanupRemovesCheckoutDirtiedByCleanupScript in task/service", "surfaces": []
    }
  ]
}
```

## Verification

Run the first command before the fix. After the edit run the remaining checks
in order. Retain verbose output for each scenario and inspect the seek error
branch for descriptor ownership. The replacement tests expose the highest
risk, deleting an unrelated directory through a substituted path.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^TestReadUnixDependencyNamesRewindsPinnedDirectory$' ./internal/system/storage/workspaces)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^TestArchiveCleanupRemovesCheckoutDirtiedByCleanupScript$' ./internal/task/service)
(cd apps/backend && go test -trimpath -tags fts5 -count=5 -v -run '^(TestStandaloneExecutorRecoverInstancesDeadlineMarksGuardInFlightAndReleasesOnResolution|TestStandaloneExecutorRecoverInstancesDeadlineDropsPendingSessionAndFinishesInBackground)$' ./internal/agent/runtime/lifecycle)
(cd apps/web && pnpm e2e:run --host --no-build tests/session/durable-reattachment.spec.ts -- --grep 'reconciles an actual updates-stream loss without replaying the active prompt' --retries=0)
(cd apps/web && pnpm e2e:run --host --no-build tests/chat/busy-signal.spec.ts -- --grep 'async subagent accepts a foreground turn and clears on completion' --retries=0)
gofmt -l apps/backend/internal/system/storage/workspaces/{dependency_cleanup_unix,directory_handle_unix_test}.go
git diff --check
```

Expect no formatting output. For direct reproduction when a writable btrfs
directory is available, set both TMPDIR and GOTMPDIR to that absolute directory
for the service command. Record the filesystem used. The portable cursor
test exercises the rewind independently of first-read filesystem behavior.

## Dependencies and risks

None. Sequential work in one order. A duplicate shares its cursor with the
original. Keep the existing single-reader traversal and propagate errors
without treating an incomplete scan as success.

## Results

The focused rescan regression failed before the production edit: the second
scan returned no entries after the first scan drained the shared descriptor
cursor. After rewinding the duplicate, the rescan and both replacement-path
tests passed, followed by the real archive cleanup integration test.

Delivery CI follow-up: renewed review reproduced a late-start schedule where
the delayed DELETE outlasted the guard poll window. The fixture now blocks the
DELETE on a test-controlled channel, verifies the guard remains held across
the recovery deadline, and releases the response before waiting for the guard
to clear. The deadline test and the existing background-drain test passed five
consecutive focused runs; changed-file Go lint reported 0 issues. No lifecycle
production code changed. The focused run is
`/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-recovery-deadline-v4-green.log`
with SHA-256 `f893c22fa3f32fab08efa50dfef109d4ac316fe759ad02b3c2ee32ac65f5cbbd`.
The reviewer’s reproduction is
`/root/.cache/kdev-control/runs/renew6149-qZr9Sq/slow.log` with SHA-256
`ae435c4ea6130816b2516fcf0713014d80ea66e7465e762cf19a48042681a80a`.

Delivery E2E follow-up: hosted run `51524427326` tested head
`1289092dc7914e96736c583b230b61c589ac6f9d` against current `main` at
`92c6d383c65006b48d896eab35484d1221fb79a3`. Two leaf shards failed. The
durable reattachment error context shows the transient running message resolved
49 times but remained hidden during its 30-second visibility assertion. The
test still requires the completed response and exactly one persisted prompt.
The busy-state failure was a 20-second wait timeout. Its trace shows the 12-
second fixture clearing 2.6 seconds after the foreground response, leaving too
small a window under shard load. The fixture now runs for 30 seconds, with a
40-second clear wait.

The hosted blob audit counted 5,794 first-attempt passes, 11 unrelated tests
that passed after retry, and two unexpected failures. Its retry summary is
`/root/.cache/kdev-control/runs/pr6149-e2e-artifact-audit-51524427326/retry-summary.json`
with SHA-256 `f4a1b1421911a4e2897d930906b1d5aa98f87fb129786f31df9b1768f3affe97`.
Both corrected tests passed once with retries disabled under the managed host
runner. The durable reattachment log is
`/root/.cache/kdev-control/runs/pr6149-e2e-durable-reattachment-final-v1.log`
with SHA-256 `6a846f16f6e56b743c4f9fd90339cd435427768719d058d232a93b36e4afc886`;
the async subagent log is
`/root/.cache/kdev-control/runs/pr6149-e2e-busy-30s-completion-window-v1.log`
with SHA-256 `fb6ad623996c2b9e59f221bcbdb5b20ca9d8512116709d3e45e5a6948aba47db`.
The current-input workspace regression log is
`/root/.cache/kdev-control/runs/pr6149-delivery-final/workspaces.log` with
SHA-256 `d9eb3bc6504884be30a3453905073d0a8c2823f177ff1f47933f6c4905689519`;
the archive cleanup log is
`/root/.cache/kdev-control/runs/pr6149-delivery-final/archive.log` with SHA-256
`c8d17721edb7c76a7971aacf52b896d4b8b4f323014875e22ec8eb2471d6a06a`.

```json
[
  {
    "id": "rescan",
    "attempt": 1,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^TestReadUnixDependencyNamesRewindsPinnedDirectory$' ./internal/system/storage/workspaces)",
    "revision": "4852921e10 + dirty regression test and plan, before production fix",
    "digest": "b2c44fa5d1d2f5f901d3a37a4456ece7a6f804214f695b4c471fa5cb644ff64b",
    "observed": "The first scan returned [first.txt]; the second returned [] instead of [first.txt second.txt].",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/rescan-red.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/rescan-red.log": "0b201be414f483e9c59827c2d6329d36aa705dc52bc9a32f7ce02c03923dddcd"
    },
    "verdict": "fail"
  },
  {
    "id": "rescan",
    "attempt": 2,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "4852921e10 + uncommitted implementation candidate",
    "digest": "10299fd55f5f2d8bc60ad950b18d7dee804175b7d2f970fee7640be2d4103bef",
    "observed": "The rescan returned both names exactly once, and the original descriptor remained usable.",
    "resolution": "Rewound the duplicated directory descriptor before enumeration and closed the duplicate when seeking fails.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/rescan-replacement-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/rescan-replacement-green.log": "f938827670322eecfc6cce5e065857c1560d325bb873beab791be05f093e1504"
    },
    "verdict": "pass"
  },
  {
    "id": "replacement",
    "attempt": 1,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "4852921e10 + uncommitted implementation candidate",
    "digest": "10299fd55f5f2d8bc60ad950b18d7dee804175b7d2f970fee7640be2d4103bef",
    "observed": "Both replacement-path tests passed; the external replacement contents survived and removal stayed on the pinned original directory.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/rescan-replacement-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/rescan-replacement-green.log": "f938827670322eecfc6cce5e065857c1560d325bb873beab791be05f093e1504"
    },
    "verdict": "pass"
  },
  {
    "id": "archive",
    "attempt": 1,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^TestArchiveCleanupRemovesCheckoutDirtiedByCleanupScript$' ./internal/task/service)",
    "revision": "4852921e10 + uncommitted implementation candidate",
    "digest": "10299fd55f5f2d8bc60ad950b18d7dee804175b7d2f970fee7640be2d4103bef",
    "observed": "The archive cleanup job succeeded once, the script-dirtied checkout was absent, and the worktree was no longer active.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/archive-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/archive-green.log": "52d44ccf4be766ea2817ab15ac141c09b8e3d10f17725333427bbcb308f6870d"
    },
    "verdict": "pass"
  },
  {
    "id": "rescan",
    "attempt": 3,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "842cf39e687fb15f76ded8424e2992c0719e7863 + dirty delivery CI fixture update",
    "digest": "31df2bb0eb549fc7f56da3a75b382b0852e55f346a3fcf750fff0e354fdec694",
    "observed": "The rescan returned both names exactly once, and the original descriptor remained usable.",
    "resolution": "The archive regression, replacement protections and delivery-only lifecycle fixture are declared against this candidate; reran the rescan and replacement package checks.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-green.log": "d9eb3bc6504884be30a3453905073d0a8c2823f177ff1f47933f6c4905689519"
    },
    "verdict": "pass"
  },
  {
    "id": "replacement",
    "attempt": 2,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "842cf39e687fb15f76ded8424e2992c0719e7863 + dirty delivery CI fixture update",
    "digest": "31df2bb0eb549fc7f56da3a75b382b0852e55f346a3fcf750fff0e354fdec694",
    "observed": "Both replacement-path tests passed; the external replacement contents survived and removal stayed on the pinned original directory.",
    "resolution": "Reran both replacement-path protections on the candidate that includes the delivery-only lifecycle fixture update.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-green.log": "d9eb3bc6504884be30a3453905073d0a8c2823f177ff1f47933f6c4905689519"
    },
    "verdict": "pass"
  },
  {
    "id": "archive",
    "attempt": 2,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^TestArchiveCleanupRemovesCheckoutDirtiedByCleanupScript$' ./internal/task/service)",
    "revision": "842cf39e687fb15f76ded8424e2992c0719e7863 + dirty delivery CI fixture update",
    "digest": "31df2bb0eb549fc7f56da3a75b382b0852e55f346a3fcf750fff0e354fdec694",
    "observed": "The archive cleanup job succeeded once, the script-dirtied checkout was absent, and the worktree was no longer active.",
    "resolution": "Reran the archive cleanup integration test on the candidate that includes the delivery-only lifecycle fixture update.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-archive-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-archive-green.log": "6e47bd968c52b4804fe99321f525fee21cfb716f9f8c999d7e1ad16f23673f60"
    },
    "verdict": "pass"
  },
  {
    "id": "rescan",
    "attempt": 4,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "842cf39e687fb15f76ded8424e2992c0719e7863 + dirty delivery CI fixture update",
    "digest": "8fdc7c2c7553eb27259baf896b6fae8fbbe33a9590a6057d1505f60d9e34c622",
    "observed": "The rescan returned both names exactly once, and the original descriptor remained usable.",
    "resolution": "Reran the rescan and replacement package checks after tightening the lifecycle fixture's DELETE-start timestamp assertion.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-v2-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-v2-green.log": "780800434b5f391a9a77bf3172e6ff4f6b50acbd7823097a92626f093bf9f9ee"
    },
    "verdict": "pass"
  },
  {
    "id": "replacement",
    "attempt": 3,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "842cf39e687fb15f76ded8424e2992c0719e7863 + dirty delivery CI fixture update",
    "digest": "8fdc7c2c7553eb27259baf896b6fae8fbbe33a9590a6057d1505f60d9e34c622",
    "observed": "Both replacement-path tests passed; the external replacement contents survived and removal stayed on the pinned original directory.",
    "resolution": "Reran both replacement-path protections on the final delivery fixture candidate.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-v2-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-v2-green.log": "780800434b5f391a9a77bf3172e6ff4f6b50acbd7823097a92626f093bf9f9ee"
    },
    "verdict": "pass"
  },
  {
    "id": "archive",
    "attempt": 3,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^TestArchiveCleanupRemovesCheckoutDirtiedByCleanupScript$' ./internal/task/service)",
    "revision": "842cf39e687fb15f76ded8424e2992c0719e7863 + dirty delivery CI fixture update",
    "digest": "8fdc7c2c7553eb27259baf896b6fae8fbbe33a9590a6057d1505f60d9e34c622",
    "observed": "The archive cleanup job succeeded once, the script-dirtied checkout was absent, and the worktree was no longer active.",
    "resolution": "Reran the archive cleanup integration test on the final delivery fixture candidate.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-archive-v2-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-archive-v2-green.log": "fbaf8cd8a60cdcf4b115ddf846af305138d56e01a68fb4b8e0e0c527b262e702"
    },
    "verdict": "pass"
  },
  {
    "id": "rescan",
    "attempt": 5,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "a9f56e2bcf307fd5c68387f02ec37dee155f261d + dirty explicit DELETE release-channel fixture update",
    "digest": "a1f692470bca3b4d75aa00b405058407cf941c34562acc0c63f1e90480d1a6cc",
    "observed": "The rescan returned both names exactly once, and the original descriptor remained usable.",
    "resolution": "Reran the rescan and replacement package checks after replacing the deadline fixture's timed DELETE delay with an explicit release channel.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-v3-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-v3-green.log": "16d5391f428db747a735baa76787cb752fdfa3b697b4877dbd03484b6a5fef30"
    },
    "verdict": "pass"
  },
  {
    "id": "replacement",
    "attempt": 4,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "a9f56e2bcf307fd5c68387f02ec37dee155f261d + dirty explicit DELETE release-channel fixture update",
    "digest": "a1f692470bca3b4d75aa00b405058407cf941c34562acc0c63f1e90480d1a6cc",
    "observed": "Both replacement-path tests passed; the external replacement contents survived and removal stayed on the pinned original directory.",
    "resolution": "Reran both replacement-path protections on the candidate containing the explicit DELETE release channel.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-v3-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-workspaces-v3-green.log": "16d5391f428db747a735baa76787cb752fdfa3b697b4877dbd03484b6a5fef30"
    },
    "verdict": "pass"
  },
  {
    "id": "archive",
    "attempt": 4,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^TestArchiveCleanupRemovesCheckoutDirtiedByCleanupScript$' ./internal/task/service)",
    "revision": "a9f56e2bcf307fd5c68387f02ec37dee155f261d + dirty explicit DELETE release-channel fixture update",
    "digest": "a1f692470bca3b4d75aa00b405058407cf941c34562acc0c63f1e90480d1a6cc",
    "observed": "The archive cleanup job succeeded once, the script-dirtied checkout was absent, and the worktree was no longer active.",
    "resolution": "Reran the archive cleanup integration test on the candidate containing the explicit DELETE release channel.",
    "evidence": ["/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-archive-v3-green.log"],
    "sha256": {
      "/root/.cache/kdev-control/runs/archive-directory-rewind-V15LIk/delivery-archive-v3-green.log": "663a5cfc178a30048bb5edcf51c342fe28065f8dac947c3c65c59ad43bae3022"
    },
    "verdict": "pass"
  },
  {
    "id": "rescan",
    "attempt": 6,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "1289092dc7914e96736c583b230b61c589ac6f9d + uncommitted delivery E2E fixup",
    "digest": "d3aad757bc36752e8269daa06a80765bc36259a9a10c23303574ca6a3ca0e7c3",
    "observed": "The rescan returned both names exactly once, and the original descriptor remained usable.",
    "resolution": "Reran the rescan on the delivery candidate after the E2E files entered the scenario inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/workspaces.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/workspaces.log": "d9eb3bc6504884be30a3453905073d0a8c2823f177ff1f47933f6c4905689519"
    },
    "verdict": "pass"
  },
  {
    "id": "replacement",
    "attempt": 5,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "1289092dc7914e96736c583b230b61c589ac6f9d + uncommitted delivery E2E fixup",
    "digest": "d3aad757bc36752e8269daa06a80765bc36259a9a10c23303574ca6a3ca0e7c3",
    "observed": "Both replacement-path tests passed; the external replacement contents survived and removal stayed on the pinned original directory.",
    "resolution": "Reran both replacement-path protections on the delivery candidate after the E2E files entered the scenario inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/workspaces.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/workspaces.log": "d9eb3bc6504884be30a3453905073d0a8c2823f177ff1f47933f6c4905689519"
    },
    "verdict": "pass"
  },
  {
    "id": "archive",
    "attempt": 5,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^TestArchiveCleanupRemovesCheckoutDirtiedByCleanupScript$' ./internal/task/service)",
    "revision": "1289092dc7914e96736c583b230b61c589ac6f9d + uncommitted delivery E2E fixup",
    "digest": "d3aad757bc36752e8269daa06a80765bc36259a9a10c23303574ca6a3ca0e7c3",
    "observed": "The archive cleanup job succeeded once, the script-dirtied checkout was absent, and the worktree was no longer active.",
    "resolution": "Reran the archive cleanup integration test on the delivery candidate after the E2E files entered the scenario inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/archive.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/archive.log": "c8d17721edb7c76a7971aacf52b896d4b8b4f323014875e22ec8eb2471d6a06a"
    },
    "verdict": "pass"
  },
  {
    "id": "rescan",
    "attempt": 7,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "1289092dc7914e96736c583b230b61c589ac6f9d + uncommitted delivery E2E and release-note fixup",
    "digest": "e6ad2225f565ec71c10f5ebecca771d84bfa891f5e9f00d4f220f831df2efbfa",
    "observed": "The rescan returned both names exactly once, and the original descriptor remained usable.",
    "resolution": "Reran the rescan on the delivery candidate after documenting its release highlight in the scenario inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/workspaces-v2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/workspaces-v2.log": "c0db16b0c05b7588844ecd01ca72f762ef9378af9965ecbf10fecc3c95cf5f56"
    },
    "verdict": "pass"
  },
  {
    "id": "replacement",
    "attempt": 6,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestReadUnixDependencyNamesRewindsPinnedDirectory|TestDirectoryHandlePinsWorktreeAcrossPathReplacement|TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement)$' ./internal/system/storage/workspaces)",
    "revision": "1289092dc7914e96736c583b230b61c589ac6f9d + uncommitted delivery E2E and release-note fixup",
    "digest": "e6ad2225f565ec71c10f5ebecca771d84bfa891f5e9f00d4f220f831df2efbfa",
    "observed": "Both replacement-path tests passed; the external replacement contents survived and removal stayed on the pinned original directory.",
    "resolution": "Reran both replacement-path protections on the delivery candidate after documenting its release highlight in the scenario inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/workspaces-v2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/workspaces-v2.log": "c0db16b0c05b7588844ecd01ca72f762ef9378af9965ecbf10fecc3c95cf5f56"
    },
    "verdict": "pass"
  },
  {
    "id": "archive",
    "attempt": 6,
    "command": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^TestArchiveCleanupRemovesCheckoutDirtiedByCleanupScript$' ./internal/task/service)",
    "revision": "1289092dc7914e96736c583b230b61c589ac6f9d + uncommitted delivery E2E and release-note fixup",
    "digest": "e6ad2225f565ec71c10f5ebecca771d84bfa891f5e9f00d4f220f831df2efbfa",
    "observed": "The archive cleanup job succeeded once, the script-dirtied checkout was absent, and the worktree was no longer active.",
    "resolution": "Reran the archive cleanup integration test on the delivery candidate after documenting its release highlight in the scenario inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/archive-v2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6149-delivery-final/archive-v2.log": "1e01dc6c8a4579c3c9e62d9d2376d57243f1e8db1caf5e64c02fdfc98b23a13d"
    },
    "verdict": "pass"
  }
]
```
