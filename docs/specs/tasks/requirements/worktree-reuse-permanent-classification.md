---
status: active
system: tasks
created: 2026-12-07
updated: 2026-12-07
owners:
  - kandev
---

# Worktree Reuse Permanent Classification Requirements

## Overview

A required task worktree that cannot be reused (identity/repository mismatch
in `reuseRequiredWorktree`) is a permanent environmental failure. It shall be
classified as permanently failed by the terminal-failure paths so the ceiling
sweep does not retry it indefinitely.

## Requirements

### REQ-TASKS-WORKTREE-REUSE-PERMANENT-001: Classify worktree reuse-unavailable as permanent

**Intent:** Launch refusals proven permanent for the environment/repository
(the `worktree.ErrReuseWorktreeUnavailable` family) are classified as
permanent by the existing terminal-failure paths instead of being retried by
the 20s ceiling sweep.

#### Acceptance criteria

- **AC-TASKS-WORKTREE-REUSE-PERMANENT-001.1:** `ceilingReplayResultFromExecution`
  and `ceilingReplayDispatchFailure` map `errors.Is(err, worktree.ErrReuseWorktreeUnavailable)`
  to `ceilingReplayPermanentlyFailedResult`.
- **AC-TASKS-WORKTREE-REUSE-PERMANENT-001.2:** `classifyLaunchFailure` returns
  `noRetry: true` for the same sentinel.
- **AC-TASKS-WORKTREE-REUSE-PERMANENT-001.3:** `HandleRunFailure` escalates
  immediately (no retry) on the same sentinel.
- **AC-TASKS-WORKTREE-REUSE-PERMANENT-001.4:** Transient failures keep the
  bounded retry path unchanged.