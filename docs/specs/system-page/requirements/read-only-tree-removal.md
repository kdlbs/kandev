---
status: active
system: system-page
created: 2026-12-11
owners:
  - kandev
---

# Read-only tree removal

## Overview

Build tools such as Bazel and the Go module cache leave directories without the owner write bit.
Kandev removes workspaces through archive cleanup, audited worktree removal, dependency cleanup,
and quarantine purge. When one of those paths meets a read-only directory, removal fails with a
permission error and the space stays in the task directory or in quarantine.

System-page owns the workspace filesystem primitives that these paths share. This requirement
does not change which workspaces are eligible for removal; that remains governed by
[Storage maintenance](storage-maintenance.md) and the
[archive contract](../../tasks/requirements/dirty-worktree-archive.md).

## Requirements

### REQ-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001: Removal of owner read-only trees

**Intent:** Authorized workspace removal reclaims trees that contain owner read-only directories.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001.1:** When an authorized permanent deletion of a quarantined task workspace finds directories owned by the service user that lack owner write or search permission, the system shall complete the deletion and record the entry as deleted.
- **AC-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001.2:** When archive task-directory cleanup, audited worktree removal, or dependency cleanup removes a tree that contains such directories, the system shall remove the tree instead of reporting a permission failure.
- **AC-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001.3:** The system shall change permissions only on directories inside the tree being removed and owned by the service user. It shall not change a symlink target, a directory outside the removed tree, or an entry owned by another user.
- **AC-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001.4:** When removal still fails, the system shall preserve the existing failure reporting: the quarantine entry shall remain failed and retryable, and archive cleanup shall remain retryable.
- **AC-SYSTEM-PAGE-READ-ONLY-TREE-REMOVAL-001.5:** Ownership, containment, retention, and symlink safety checks shall run before removal exactly as before. Permission repair shall not authorize removal of any additional path.

## Exclusions

Windows read-only file attributes, directories without owner read permission, entries owned by
other users, and changes to which workspaces are eligible for removal are outside this requirement.

## System design

[Read-only tree removal](../system-design/storage-read-only-tree-removal.md). The
[fix package](../../../plans/read-only-workspace-removal/plan.md) records implementation and
verification evidence.
