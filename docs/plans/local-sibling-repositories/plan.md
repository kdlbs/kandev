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
   primary checkout, run Git against the registered checkout. Inspect the
   shared entry under its lock, never through a provisional Git path.
2. Lock potential case aliases together in sorted order through rollback.
   Check each spelling on disk so distinct entries stay distinct. Reuse a
   matching link, but never roll it back. Capture a new link's identity in
   staging and publish without replacing an existing entry.
3. On resume or cold start, distinguish a stale managed link from a user's
   conflicting link. Validate the source before repairing a direct child of
   a verified managed root. Keep the established working directory.

## Work orders

- [x] [Task 01: Validate and reconcile Local checkouts](task-01-local-checkouts.md)

## Verification results

The focused macOS run passed 79 top-level tests across lifecycle, executor
and worktree, including case aliases on a case-insensitive volume, replacement
links and rollback during Git validation. The locks
coordinate in-process writers only; the last identity check and unlink are
not atomic against external writers. Resume used simulated agentctl with the
old checkout still on disk. This run did not exercise a dangling managed link,
Windows, or a live client and agent.
