---
status: active
system: platform
created: 2026-11-30
owners:
  - kandev
---

# Git Rebase Reset Notification Requirements

## Overview

Users rebase the task workspace's current branch after merging a pull request
into the baseline. Clients must re-analyze branch changes as soon as that
rebase rewrites history, without waiting for the next Git polling cycle.

## Requirements

### REQ-PLATFORM-GIT-REBASE-RESET-001: Immediate reset notification after rebase

**Intent:** A successful in-process rebase that rewrites the current branch
HEAD notifies clients immediately so branch-change analysis restarts without
waiting for polling.

#### Acceptance criteria

- **AC-PLATFORM-GIT-REBASE-RESET-001.1:** A successful in-process rebase of the
  task workspace's current branch shall publish a Git reset notification
  carrying the previous and current HEAD immediately after the rebase
  completes, and shall schedule a fresh Git-status observation for the
  repository. A rebase that leaves the current HEAD unchanged shall not
  publish a reset notification. Existing reset-event ordering, subscriber
  delivery, and snapshot-acceptance rules remain in force.

## Out of scope

- Client-side reset-event handling, which is owned by the workspace Git status
  contract.
- Polling cadence, subprocess admission, and snapshot acceptance rules.

## System design

See the [rebase reset notification design](../system-design/git-rebase-reset-notification.md).
