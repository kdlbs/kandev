---
id: "01-portable-tests-and-recovery"
title: "Portable backend tests and pinned checkout recovery on macOS"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-BACKEND-TESTS-001
  - REQ-PLATFORM-BACKEND-TESTS-002
  - REQ-TASKS-WORKTREE-METADATA-RECOVERY-004
acceptance_criteria:
  - AC-PLATFORM-BACKEND-TESTS-001.1
  - AC-PLATFORM-BACKEND-TESTS-001.2
  - AC-PLATFORM-BACKEND-TESTS-002.1
  - AC-PLATFORM-BACKEND-TESTS-002.2
  - AC-TASKS-WORKTREE-METADATA-RECOVERY-004.1
  - AC-TASKS-WORKTREE-METADATA-RECOVERY-004.5
system_design:
  - ../../specs/platform/system-design/backend-test-portability.md
  - ../../specs/tasks/system-design/worktree-metadata-recovery.md
---

# Task 01: Portable tests and pinned recovery

## Summary

Run Make test targets on macOS in an owned temporary directory, repair
host-dependent fixtures, and restore missing checkouts through `fchdir`.

## In scope

- `scripts/test-go-darwin.sh` and its Make integration.
- Fixtures that assumed Linux behavior or ambient configuration.
- Entering the pinned checkout directory with the `gitinit` helper.

## Out of scope

Git cleanup errors, package time limits and macOS CI.

## Acceptance

1. Missing-checkout recovery succeeds on macOS through the pinned directory.
2. The wrapper keeps test opt-ins and the child exit status, and removes its
   own temporary directory.

## Verification

```bash
bash scripts/test-go-darwin.test.sh
cd apps/backend
bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -timeout=30m \
  ./internal/task/gitinit ./internal/worktree ./internal/orchestrator/executor
```

## Results

`gitinit` and `orchestrator/executor` pass. `worktree` has two timing and lock
tests that also fail without this change, and one that fails only under load.
