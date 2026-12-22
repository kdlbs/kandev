---
id: "01-notify-reset-after-rebase"
title: "Notify Git reset immediately after a successful rebase"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-GIT-REBASE-RESET-001
acceptance_criteria:
  - AC-PLATFORM-GIT-REBASE-RESET-001.1
system_design:
  - ../../specs/platform/system-design/git-rebase-reset-notification.md
---

# Task 01: Notify Git reset immediately after a successful rebase

## Summary

Publish the existing `GitResetNotification` from the workspace tracker as soon
as an in-process rebase rewrites the current branch HEAD, and trigger a fresh
status observation, so the Changes panel re-analyzes branch changes right away
instead of waiting for the next polling cycle.

## In scope

- `agentctl/server/process/git.go` rebase completion path: capture the HEAD
  before the rebase, publish the reset notification with the previous and
  current HEAD when the HEAD changed, and refresh Git status.
- A regression test asserting the notification carries both revisions and is
  skipped when the HEAD is unchanged.
- The linked requirement, system design, and this delivery package.

## Out of scope

- Client-side reset-event handling, which already exists for polling-detected
  history rewrites.
- Polling cadence, subprocess admission, and snapshot acceptance rules.

## Acceptance

- A successful rebase that changes the current HEAD publishes a reset
  notification with the previous and current HEAD immediately after the
  rebase completes, and a fresh status observation follows.
- A successful rebase that leaves the current HEAD unchanged publishes no
  reset notification.
- The backend agentctl process package tests pass.

## Verification

Run the focused regression and package tests from `apps/backend`:

```bash
go test ./internal/agentctl/server/process -run TestRebaseNotifiesHistoryRewrite -count=1
go test ./internal/agentctl/server/process -count=1
```

## Files Likely Touched

- `apps/backend/internal/agentctl/server/process/git.go`
- `apps/backend/internal/agentctl/server/process/git_rebase_reset_notification_test.go`
- `docs/specs/platform/requirements/git-rebase-reset-notification.md`
- `docs/specs/platform/system-design/git-rebase-reset-notification.md`
- `docs/plans/git-rebase-reset-notification/plan.md`
- `docs/plans/git-rebase-reset-notification/task-01-notify-reset-after-rebase.md`

## Dependencies

None.

## Results

Implemented the immediate reset publication after a successful rebase.

- The rebase path captures the HEAD before rebasing and publishes
  `GitResetNotification` with the previous and current HEAD when the rebase
  changed the HEAD, then schedules a status refresh.
- Added `TestRebaseNotifiesHistoryRewrite`, which fails without the fix
  because no reset event arrived after a HEAD-changing rebase, and asserts
  the unchanged-HEAD case publishes no event.
- The focused regression and the process package tests pass.
