---
status: current
system: system-page
requirements:
  - REQ-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001
created: 2026-12-11
owners:
  - kandev
---

# Read-only tree removal

## Purpose and boundaries

System-page owns the workspace filesystem primitives in
`internal/system/storage/workspaces`. Task archive cleanup, audited worktree removal, dependency
cleanup, and workspace quarantine all delete trees through them. This design changes how those
primitives handle owner read-only directories. It does not change which paths are eligible for
removal; the [archive contract](../../tasks/requirements/dirty-worktree-archive.md) and the
[storage maintenance policy](storage-maintenance-01.md) still decide that.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001` | [Components and responsibilities](#components-and-responsibilities), [Security](#security) |

## Components and responsibilities

- **Unix descriptor remover** (`dependency_cleanup_unix.go`): `removeUnixDependencyContents` walks
  the tree through `O_NOFOLLOW` directory descriptors. `fstatatUnixTreeEntry` and
  `unlinkUnixTreeEntry` inspect and unlink each entry. If `fstatat` or `unlinkat` returns `EACCES`
  or `EPERM`, it calls `fstat` on the held parent descriptor. When the service user owns that
  directory and owner `rwx` is incomplete, it calls `fchmod` to add owner `rwx` and retries once.
  The repair applies only to descriptors for directories inside the removed tree, never to the
  parent of the tree root.
- **Pinned directory handle** (`unixDirectoryHandle.RemoveDirectory`): reuses the same content
  remover, so archive task-directory cleanup and audited worktree removal gain the same behavior.
- **Workspace quarantine purge** (`Provider.permanentDelete`): on Unix, `removeQuarantinedTree`
  canonicalizes the already-validated task trash root once (preserving homes beneath a symlinked
  ancestor) and deletes the quarantine entry through the descriptor remover with `O_NOFOLLOW` for
  everything below that root, instead of `os.RemoveAll` or a separate pre-walk. An already absent
  entry counts as deleted. Windows keeps `os.RemoveAll`, because the Windows handle remover skips
  reparse points instead of unlinking them.

## Control flow

1. The caller completes its existing ownership, containment, retention, and symlink checks.
2. The remover opens the target without following links and enumerates entries through its
   descriptor.
3. Each file or empty directory is unlinked relative to its parent descriptor. A permission
   failure triggers at most one owner-permission repair on that parent descriptor and one retry.
4. Failures that remain, such as a directory without the owner read bit, an immutable flag, or a
   foreign owner, propagate unchanged to the caller's existing failure handling.

## Failure and recovery

A failed purge still transitions the quarantine entry to `failed` with the error text and stays
retryable. Archive cleanup keeps its durable retry. A partial removal can leave some directories
with added owner permissions; this only affects content that was already authorized for deletion.

## Persistence

No schema, settings, or persisted state change.

## Security

Permissions change only through an already open descriptor that was reached without following
links, so a concurrent rename or symlink swap cannot redirect the change. The repair adds owner
bits to a directory the service user already owns; it cannot grant access to another user's
entries. Symlink targets are never opened or modified.

## Observability

Existing purge results, quarantine failure messages, and archive cleanup diagnostics are unchanged.
