---
created: 2026-12-24
status: implemented
requirements:
  - REQ-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002
  - REQ-AGENTS-MCP-PREP-002
system_design:
  - ../../specs/ui/system-design/agent-launch-prompt-composer.md
  - ../../specs/agents/system-design/agent-mcp-preparation.md
legacy_specs: []
---

# Implementation Plan: Responsive New Agent launch

## Overview

Close the New Agent dialog when a non-passthrough session is accepted, and stop
reporting a successful MCP approval as failed on macOS. The two work orders are
independent.

## Confirmed root causes

Both come from task `642b1523-469e-4664-b302-c9b199e60e47`, session
`0f9bbf8a-520d-4f5b-83f8-7ea68a623a96`, on 2026-12-24 (UTC backend logs).

**Slow dialog.** The form awaits `session.launch`, which returns only after
environment and MCP preparation.

| Time | Event |
| --- | --- |
| 17:04:43.772 | `session.launch` received |
| 17:04:43.830 | Session created |
| 17:04:43.912 | Launch of the prepared session starts |
| 17:04:55.372 | Preparation completes |
| 17:04:55.393 | Agent launched; the response can return |

The dialog waited about 11.6 s. Acceptance was possible after about 0.14 s.

**False approval error.** `cursor-agent mcp enable kandev-rich-output` exited 0.
The cleanup `SIGKILL` to its process group then returned `EPERM`.
`attachNativeMCPProcess` ignores only `ESRCH`, so approval was recorded as
`cleanup_failed` and verification was skipped. The same failure occurred at
10:34:01 for `kandev-walkthroughs` in another task.

A temporary macOS probe reproduced the signal result in 3 of 3 runs. The leader
exited 0, the group held only a zombie, `SIGKILL` returned `EPERM`, and the group
was gone 84 to 135 ms later. The incident's process table was not captured, so
the zombie state there is inferred from the matching result.

The separate `plugin-atlassian-atlassian` row is a genuine sign-in requirement,
not part of this defect.

## Scope

### In scope

- Opt-in launch acceptance for New Agent and handoff on desktop and phone.
- Prompt preview during preparation and after startup failure.
- Verified process-group exit after a cleanup signal error.

### Out of scope

- Faster MCP preparation, and Atlassian sign-in.
- Launch timing for other `session.launch` callers.
- The shell and terminal paths fixed by
  [PR #6171](https://github.com/kdlbs/kandev/pull/6171). That code is in another
  package and unmerged; this plan does not depend on it.

## Technical approach

Task 01 changes only the Unix process guard. Task 02 adds one request field, one
acceptance callback in `startTaskOptions`, and one tracked worker. It reuses the
existing created event, prompt preview, progress events, and failure recording.
Passthrough profiles omit the opt-in and retain synchronous launch. Accepted
ownership is persisted before returning; after restart, status recovery marks a
pending session failed only when no executor record exists. A two-request
prepare/start flow was rejected because the browser would then own the second
step and could strand a session if the page closed.

## ASCII UI preview

UI-01: New Agent submit (AC 002.1 to 002.4). The dialog layout is unchanged.

```text
Before                              After, desktop
+ New agent in <task> ---------+    [1 Opus] [2 Luna *] [+]
| Profile / Context / Prompt   |    +--------------------------------+
|        [Cancel] [Creating...]|    |          check the plan/specs  |
+------------------------------+    | v Preparing environment        |
  blocks for about 11 s             |   ok Validate repository       |
                                    |   .. Approve server: kandev    |
After, phone                        +--------------------------------+
+--------------------+
| Session 2: Luna    |              Rejected before acceptance:
|    check the plan  |              dialog stays open with its draft,
| v Preparing        |              error toast, [Start Agent] enabled
|   .. Approve server|
+--------------------+
```

## Tests

| Acceptance | Evidence |
| --- | --- |
| AC-AGENTS-MCP-PREP-002.11 | `cursor_native_mcp_unix_test.go`: `TestNativeMCPCleanupSignalErrorRequiresGroupExit` |
| 002.1, 002.3, 002.4, 002.5 | `session_launch_accept_test.go`: blocked launch, early rejection, late failure, cancellation, shutdown, and restart recovery with and without an executor record |
| 002.2 | `session_launch_accept_test.go`: a live pending session needs no resume or restore. `manager_execution_passthrough_test.go`: `TestEnsurePassthroughExecutionWaitsForPendingLaunch` |
| 002.1, 002.3 | `new-session-form-actions.test.ts`: non-passthrough request flag, synchronous passthrough launch, close on acceptance, draft kept on rejection |
| 002.2, 002.4 | `new-session-acceptance-helpers.ts`: startup failure and recovery actions are asserted before and after reload |

## E2E tests

Extend `new-session-dialog.spec.ts` (`chromium`) and
`mobile-new-session-dialog.spec.ts` (`mobile-chrome`) for AC 002.1, 002.2, and 002.4.

## Work orders

- [x] [Task 01: Confirm MCP process exit](task-01-confirm-mcp-exit.md)
- [x] [Task 02: Return on launch acceptance](task-02-launch-acceptance.md)

## Verification results

Both work orders passed their initial implementation checks on 2026-12-24.
The launch acceptance recovery and passthrough behavior were refined during PR
fixup; current local evidence is recorded in Task 02 Results, and hosted checks
are tracked on the PR head.

## Risks

- Failures that were toasts become session state. Every error after acceptance
  must reach `handleSessionLaunchFailure`.
- Terminal-mode sessions become active before their PTY exists. Task creation
  already has this state; Task 02 must check it for New Agent.
- An active session without an execution can trigger automatic recovery that
  competes with its own launch. Task 02 guards session status and terminal
  recovery while the launch is pending.
