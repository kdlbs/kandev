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

A confirmed refusal to reuse a required task worktree is a permanent launch
failure. An inconclusive database, Git, or filesystem inspection is a
retryable failure. The system shall distinguish these outcomes so it does not
discard a launch request when the cause can recover.

## Requirements

### REQ-TASKS-WORKTREE-REUSE-PERMANENT-001: Classify confirmed worktree reuse refusals

**Intent:** A confirmed worktree or repository refusal stops a launch that
cannot succeed with the current workspace state. An inconclusive inspection
keeps the existing bounded retry behavior.

#### Acceptance criteria

- **AC-TASKS-WORKTREE-REUSE-PERMANENT-001.1:** When the system confirms that a
  required workspace cannot be reused, the ceiling sweep shall drop the
  matching deferred launch.
- **AC-TASKS-WORKTREE-REUSE-PERMANENT-001.2:** When a confirmed refusal stops a
  session launch, the session recovery state shall not offer an ordinary
  retry action.
- **AC-TASKS-WORKTREE-REUSE-PERMANENT-001.3:** When an Office launch fails with
  a confirmed refusal, Office shall fail and escalate the run without a retry.
- **AC-TASKS-WORKTREE-REUSE-PERMANENT-001.4:** When database, Git, or
  filesystem inspection cannot confirm the workspace state, the system shall
  preserve the original cause and keep the bounded retry path.
- **AC-TASKS-WORKTREE-REUSE-PERMANENT-001.5:** If a replay fails after it
  binds an Office run to a session, Office shall fail that exact run claim
  before the orchestrator removes the matching deferral. A successor claim
  shall remain unchanged, and the deferral shall remain when settlement fails.

## Exclusions

- This requirement does not change retry limits, backoff, or notification
  behavior.
- This requirement does not make an inconclusive workspace inspection
  permanent.
