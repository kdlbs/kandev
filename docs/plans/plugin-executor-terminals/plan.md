---
created: 2026-12-06
status: done
requirements:
  - REQ-TASKS-TERMINAL-TARGET-002
system_design:
  - ../../specs/tasks/system-design/terminal-target-lifecycle.md
legacy_specs: []
---

# Open plugin executor terminals in the provider runtime

## Overview

Terminals for sessions on plugin executors started a shell on the Kandev host
instead of in the provider runtime. Plugin executions did not carry the
`is_remote` flag, and the routing checks did not recognize the plugin remote
runtime, so the gateway chose the host shell path.

## Scope

- Mark plugin executor metadata remote at launch and recovery.
- Recognize the plugin remote runtime and executor type in remote-session and
  container-shell routing.
- Keep the remote flag on inventory checkpoints of existing rows.

## Exclusions

- Changes to the shared remote shell path: initial command replay, agentctl
  teardown on close, terminal liveness, and working directory.
- New API fields, settings, or UI changes.

## Approach

Reuse the existing remote shell path that other remote executors use. The
[terminal target requirements](../../specs/tasks/requirements/terminal-target-lifecycle.md)
define acceptance criteria 002.1 to 002.3. The
[terminal target design](../../specs/tasks/system-design/terminal-target-lifecycle.md#plugin-executor-terminals)
defines the routing and persistence boundaries.

## Work order

- [x] [Task 01 – Route plugin executor terminals through agentctl](task-01-route-plugin-terminals.md)

## Risks

Plugin terminals now share the remote shell path's existing limits. Those are
tracked separately and do not change host-shell behavior for local executors.
