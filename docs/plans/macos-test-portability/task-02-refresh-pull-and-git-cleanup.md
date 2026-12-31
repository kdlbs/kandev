---
id: "02-refresh-pull-and-git-cleanup"
title: "Preserve local edits on refresh and clean up Git groups on macOS"
status: done
wave: 2
depends_on: ["01-portable-tests-and-recovery"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-WORKTREE-BASE-REFRESH-001
acceptance_criteria:
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.31
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.34
system_design:
  - ../../specs/workspaces/system-design/worktree-base-refresh-recovery.md
---

# Task 02: Refresh pull, Git cleanup and remaining test failures

## Summary

Keep user Git settings out of the base refresh pull, stop reporting a false
cleanup error on macOS, and remove host-dependent test failures.

## In scope

- `--no-rebase --no-autostash` on the base refresh pull.
- Confirming process-group exit after `EPERM` in Git cleanup.
- Test fixtures affected by slow first launch, load or global Git ignore rules.

## Out of scope

User-initiated pulls, package time limits and macOS CI.

## Acceptance

1. A lock failure during refresh leaves local edits in the checkout, and the
   retry completes the fast-forward.
2. A finished Git command does not fail when its process group is already
   exiting.

## Verification

```bash
cd apps/backend
bash ../../scripts/test-go-darwin.sh go test -count=1 -timeout=30m \
  ./internal/worktree ./internal/common/subproc
```

## Results

Regression tests for both behaviors failed before the change and pass after it.
`agentctl/server/process` passes apart from the fixture repaired here when given
a longer limit than the default.
