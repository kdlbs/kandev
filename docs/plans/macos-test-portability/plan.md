---
status: done
created: 2026-12-31
---

# macOS backend test portability and checkout recovery

## Overview

Backend tests did not run cleanly on macOS, and missing-checkout recovery failed
there because `/bin/sh` cannot change into a `/dev/fd` directory.

- Requirements: [backend test portability](../../specs/platform/requirements/backend-test-portability.md),
  [worktree metadata recovery](../../specs/tasks/requirements/worktree-metadata-recovery.md)
- System designs: [backend test portability](../../specs/platform/system-design/backend-test-portability.md),
  [worktree metadata recovery](../../specs/tasks/system-design/worktree-metadata-recovery.md)

## Work orders

- [x] [Task 01: portable tests and pinned recovery](task-01-portable-tests-and-recovery.md)

## Not covered

The full suite does not yet pass on macOS. Open problems:

- Git process-group cleanup sometimes reports `operation not permitted`.
- Some packages exceed Go's default 10-minute limit.
- A few timing-bound tests fail on a loaded host.
- No CI job runs the backend tests on macOS.
