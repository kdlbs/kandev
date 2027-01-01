---
created: 2026-12-11
status: implemented
requirements:
  - REQ-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001
system_design:
  - ../../specs/system-page/system-design/storage-read-only-tree-removal.md
legacy_specs: []
---

# Implementation Plan: Read-only Workspace Removal

## Overview

Make every Kandev workspace removal path reclaim trees that contain owner read-only directories.
One sequential work order covers the Unix descriptor remover, the workspace quarantine purge,
regression tests, and public documentation.

## Confirmed root cause and evidence

Bazel output trees and Go module caches contain `0555` directories. A directory without the owner
write bit cannot unlink its entries, so `unlinkat` returns `EACCES`.

- `removeUnixDependencyContents` unlinks entries without repairing permissions. It backs
  `RemoveDirectoryNoFollow` and `unixDirectoryHandle.RemoveDirectory`, which are used by archive
  task-directory cleanup, audited worktree removal, and dependency cleanup.
- `Provider.permanentDelete` calls `os.RemoveAll` on the quarantine path, which fails the same way.
  The entry transitions to `failed` and the bytes stay in `~/.kandev/trash`.

A real macOS installation had 7.4 GB of trash that `rm -rf` could not delete until `chmod -R u+w`.
The regression tests below reproduce this: without the fix, each one fails with
`permission denied`.

## Scope

### In scope

- Owner-permission repair through held directory descriptors in the Unix remover.
- Unix workspace quarantine purge through the no-follow descriptor remover.
- Unix regression tests and public documentation for the behavior and the cleanup-script
  recommendation for path-keyed tool caches.

### Out of scope

- Windows read-only file attributes.
- Retention policy, stale-workspace reporting, unregistered worktree discovery, and Bazel output
  base cleanup. The PR description proposes these as later phases.
- Changes to which workspaces are eligible for removal.

## Technical approach

`fstatatUnixTreeEntry` and `unlinkUnixTreeEntry` use `grantUnixOwnerDirectoryAccess` to repair
permissions on held directory descriptors. On Unix, `removeQuarantinedTree` resolves symlinks
above the common anchor of the tasks and trash roots. `removeDependencyDirectory` opens the
anchor and each path component to the quarantine entry with `O_NOFOLLOW`. A missing entry counts
as deleted. On Windows, `removeQuarantinedTree` uses `os.RemoveAll`.

## Tests

The original tests in `readonly_removal_unix_test.go` run as an unprivileged user on Unix.

- `TestRemoveDirectoryNoFollowRemovesOwnerReadOnlyTree` (001.2)
- `TestDirectoryHandleRemovesOwnerReadOnlyTree` (001.2)
- `TestReadOnlyTreeRemovalLeavesSymlinkTargetUnchanged` (001.3)
- `TestPermanentDeleteRemovesOwnerReadOnlyQuarantine` (001.1)

Additional permission tests cover directories without owner search permission and a read-only
parent outside the target. `TestPermanentDeleteSupportsSymlinkedHomeAncestor` covers a symlink
above the common anchor. `TestRemoveQuarantinedTreeRejectsReplacementSymlink` covers replacements at
the common anchor and the task trash path (001.5). Existing retention, confirmation, and failure
tests cover 001.4 and 001.5.

## Work orders

- [x] [Task 01: Remove owner read-only trees](task-01-read-only-tree-removal.md)

## Verification results

- Red: all four new tests failed with `permission denied` with the production change stashed.
- Green: all four new tests pass.
- All `internal/system/storage/...` packages pass. Removal-related worktree tests pass except one
  macOS-only failure that also fails on the unmodified base.
- Scoped lint, Windows cross-compilation, spec validation, and public-docs validation pass.
  Details are in the work order.
- After the review fixes, all ten storage and worktree packages passed on Linux. All eleven
  focused workspace tests passed as an unprivileged user.

## Risks

- The permission tests require an unprivileged user. The symlink replacement test also runs as root.
