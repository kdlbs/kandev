---
created: 2026-12-20
status: complete
requirements:
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-003
system_design:
  - ../../specs/tasks/system-design/additional-session-workspace-reuse.md
legacy_specs: []
---

# Local tasks with sibling repositories

## Overview

In [#5995](https://github.com/kdlbs/kandev/issues/5995), Local rejected a
second checkout beside the primary because its link inside the primary did
not exist yet. This records the fix against the existing [workspace identity
requirements](../../specs/tasks/requirements/additional-session-workspace-reuse.md)
and [launch admission design](../../specs/tasks/system-design/additional-session-workspace-reuse.md#launch-admission).

## Approach and risks

1. Keep validation read-only. For an implicitly placed secondary in the
   primary checkout, validate the registered Git checkout if the entry is
   absent. If present, require the entry to resolve to that exact checkout.
2. Check for duplicate destinations before linking. A later failure must not
   leave new links in a user checkout or remove a replacement during rollback.
3. On resume or cold start, distinguish a stale managed link from a user's
   conflicting link. Validate the source before repairing a direct child of
   a verified managed root. Keep the established working directory.

## Work orders

- [x] [Task 01: Validate and reconcile Local checkouts](task-01-local-checkouts.md)

## Verification results

The focused macOS run passed 72 top-level tests across lifecycle, executor
and worktree. Resume used simulated agentctl. The old checkout remained on
disk during repointing; this does not cover a dangling managed link or
concurrent launches creating the same link. Windows and a live client and
agent were not tested.
