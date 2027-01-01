---
status: current
system: platform
requirements:
  - REQ-PLATFORM-GIT-REBASE-RESET-001
created: 2026-11-30
owners:
  - kandev
---

# Git Rebase Reset Notification Design

## Purpose and boundaries

The workspace tracker publishes Git reset notifications when history is
rewritten. Polling detects such rewrites asynchronously, but an in-process
rebase initiated through the task workspace completes synchronously inside the
agentctl process. This design makes that path publish the same reset signal at
completion time. It does not change client-side reset handling, polling, or
snapshot acceptance.

## Requirement mapping

| Criteria | Design section |
| --- | --- |
| 001.1 | Rebase completion publication |

## Rebase completion publication

The rebase command path in `agentctl/server/process/git.go` captures the
current HEAD before it invokes the rebase. When the rebase succeeds, it reads
the current HEAD again and compares the revisions.

- A changed HEAD publishes the existing `GitResetNotification` through the
  workspace tracker with the previous and current HEAD and the repository
  name, then schedules a fresh Git-status observation so connected clients
  receive both the reset signal and updated status without waiting for the
  next polling cycle.
- An unchanged HEAD publishes nothing, because no history rewrite occurred.

The notification reuses the existing wire shape and subscriber delivery, so
client handling matches the polling-detected reset path.
