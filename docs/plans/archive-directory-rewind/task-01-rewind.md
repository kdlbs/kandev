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

## Acceptance

1. The second scan returns both names and the original descriptor remains usable.
2. Replacement paths stay protected and cleanup propagates rewind failures.
3. Script-created dirt disappears with the checkout in one successful archive job.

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
    "apps/backend/internal/task/service/resource_cleanup_archive_reclaim_test.go"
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
  }
]
```
