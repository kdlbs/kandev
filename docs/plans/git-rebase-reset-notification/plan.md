---
status: done
created: 2026-11-30
requirements:
  - REQ-PLATFORM-GIT-REBASE-RESET-001
system_design:
  - ../../specs/platform/system-design/git-rebase-reset-notification.md
---

# Git rebase reset notification

## Overview

After a user rebases the task workspace's current branch onto a merged
baseline, the Changes panel kept showing the pre-rebase commits until the next
Git polling cycle re-detected the rewritten history. The workspace tracker
already publishes reset notifications for polling-detected rewrites, but the
in-process rebase path never published one. This package closes that gap so
clients re-analyze branch changes immediately after the rebase completes.

## Technical approach

Capture the current HEAD before the rebase and compare it with the HEAD after
a successful rebase. When the HEAD changed, publish the existing
`GitResetNotification` with the previous and current HEAD through the
workspace tracker and schedule a fresh Git-status observation. When the HEAD is
unchanged, publish nothing. Client-side reset handling is unchanged.

## Delivery order

1. [Task 01: Notify Git reset immediately after a successful rebase](task-01-notify-reset-after-rebase.md)

## Verification strategy

- Add a focused regression asserting the notification carries the previous and
  current HEAD for a HEAD-changing rebase and no notification for an
  unchanged-HEAD rebase.
- Run the `agentctl/server/process` package tests.

## Verification results

- `go test ./internal/agentctl/server/process -run TestRebaseNotifiesHistoryRewrite -count=1` passed.
- `go test ./internal/agentctl/server/process -count=1` passed.
