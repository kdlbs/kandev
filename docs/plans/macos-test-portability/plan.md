---
status: done
created: 2026-12-31
requirements:
  - REQ-PLATFORM-BACKEND-TESTS-001
  - REQ-PLATFORM-BACKEND-TESTS-002
  - REQ-TASKS-WORKTREE-METADATA-RECOVERY-004
  - REQ-WORKSPACES-WORKTREE-BASE-REFRESH-001
system_design:
  - ../../specs/platform/system-design/backend-test-portability.md
  - ../../specs/tasks/system-design/worktree-metadata-recovery.md
  - ../../specs/workspaces/system-design/worktree-base-refresh-recovery.md
---

# macOS backend test portability and checkout recovery

## Overview

Backend tests did not run cleanly on macOS, and missing-checkout recovery failed
there because `/bin/sh` cannot change into a `/dev/fd` directory.

- `REQ-PLATFORM-BACKEND-TESTS-001` and `REQ-PLATFORM-BACKEND-TESTS-002`:
  [backend test portability](../../specs/platform/requirements/backend-test-portability.md)
- `REQ-TASKS-WORKTREE-METADATA-RECOVERY-004`:
  [worktree metadata recovery](../../specs/tasks/requirements/worktree-metadata-recovery.md)
- `REQ-WORKSPACES-WORKTREE-BASE-REFRESH-001`:
  [worktree base refresh](../../specs/workspaces/requirements/worktree-base-refresh.md),
  with its [lock recovery design](../../specs/workspaces/system-design/worktree-base-refresh-recovery.md)
- System designs:
  [docs/specs/platform/system-design/backend-test-portability.md](../../specs/platform/system-design/backend-test-portability.md),
  [docs/specs/tasks/system-design/worktree-metadata-recovery.md](../../specs/tasks/system-design/worktree-metadata-recovery.md)

## Work orders

- [x] [Task 01: portable tests and pinned recovery](task-01-portable-tests-and-recovery.md)
- [x] [Task 02: refresh pull, Git cleanup and remaining test failures](task-02-refresh-pull-and-git-cleanup.md)

## Not covered

- Some packages exceed Go's default 10-minute limit on macOS.
- No CI job runs the backend tests on macOS.
