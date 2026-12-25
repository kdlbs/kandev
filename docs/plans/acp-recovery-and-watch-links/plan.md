---
created: 2026-12-25
status: implemented
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
  - REQ-AGENTS-ACP-V2-001
  - REQ-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001
  - REQ-INTEGRATIONS-GITLAB-WATCH-LINK-001
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-002
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
  - ../../specs/agents/system-design/acp-v2-preview.md
  - ../../specs/platform/system-design/session-config-cross-agent-reconcile.md
  - ../../specs/integrations/system-design/gitlab-integration-03.md
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
legacy_specs: []
---

# ACP recovery, protocol replay and GitLab watch links

## Overview

One pull request fixes four reported defects:

| Issue | Defect | Root cause |
| --- | --- | --- |
| [#6178](https://github.com/kdlbs/kandev/issues/6178) | A refused agent-started turn leaves the task silent | `settleUnsolicitedNotification` ignores an idle error when no activity was armed |
| [#6179](https://github.com/kdlbs/kandev/issues/6179) | An agent started on a prepared workspace uses ACP v1, then inherited booleans break reset | `canLaunchACPV2` requires `StartAgent`, and replay converts only toward boolean |
| [#6166](https://github.com/kdlbs/kandev/issues/6166) | A GitLab review-watch task has no linked merge request | `AttachTaskID` writes only the watch reservation |
| [#6165](https://github.com/kdlbs/kandev/issues/6165) | Resume session is offered next to the route notice and then rejected | Recovery choices ignore `route_state` |

## Scope

Four independent behavior changes, delivered together. No schema, API, setting
or user-facing copy change.

Excluded:

- #6181 stays with its current assignee. #6182 is fixed by PR #6110.
- Account failover after a refusal also needs #6162 and #6164. This package
  makes the failure visible.
- #6179 suggests continuing a reset past a rejected option. The
  [reset decision](../../decisions/2026-08-18-context-reset-preserves-runtime-configuration.md)
  requires the reset to fail, so that suggestion is not adopted.
- Workflow transitions on merge (#6167) and links for existing watch tasks.

## Technical approach

Task 01 lets an idle error settle once when this connection saw `running`, and
never marks that settlement as maintenance.

Task 02 removes the `StartAgent` condition so that the stored preference records
eligibility, and adds one shared on/off select conversion to both replay paths.

Task 03 adds one GitLab service method that links the event's merge request with
the existing repository checks, called after the reservation is assigned.

Task 04 moves the route-state rules into one web module used by the route
notice, the recovery card and the stopped banner.

Shared provider paths:

| Path | Input | Result | Evidence |
| --- | --- | --- | --- |
| Any ACP v2 agent | running, idle error, no output | One visible failure | Task 01 wire test |
| Any ACP v2 agent | stale or repeated idle error | Nothing | Task 01 wire test |
| Local ACP, prepared workspace | agent started later | v2 offered, v1 fallback kept | Task 02 selection and start tests |
| SSH, Docker, passthrough, gateway, auth policy, non-task MCP modes | any launch | Unchanged | Existing `TestLocalACPSelection` cases |
| Unique boolean option | saved on/off | Unchanged conversion | Existing replay tests |
| Unique select, exactly on and off | saved true/false | on/off | Task 02 replay tests |
| Codex speed select, other selects, ambiguous evidence | any saved value | Unchanged | Task 02 negative controls |

## ASCII UI preview

Rendered change in Task 04 only. Entry point: a task chat whose dynamic route is
`action_required`. "Before" is from source; it has not been captured from a
running build.

### UI-01: Failed session with a pending route, desktop

Before:

```text
+--------------------------------------------------------------------+
| ! This route needs a recovery action.                              |
|   <reason>                     [Retry now] [Skip now] [Stop]       |
+--------------------------------------------------------------------+
| ! Session recovery failed                                          |
|   <cause>                                                          |
|   [Resume session] [Start fresh session]      <- backend rejects   |
|   > Technical details                                              |
+--------------------------------------------------------------------+
```

After:

```text
+--------------------------------------------------------------------+
| ! This route needs a recovery action.                              |
|   <reason>                     [Retry now] [Skip now] [Stop]       |
+--------------------------------------------------------------------+
| ! Session recovery failed                                          |
|   <cause>                                                          |
|   > Technical details                                              |
+--------------------------------------------------------------------+
```

### UI-02: Failed session with a pending route, phone

```text
+------------------------------+
| ! This route needs a         |
|   recovery action.           |
|   <reason>                   |
| [Retry now] [Skip now]       |
| [Stop]                       |
+------------------------------+
| ! Session recovery failed    |
|   <cause>                    |
|   > Technical details        |
+------------------------------+
```

Required: the route notice stays first with its existing controls, the card
keeps cause and details, and rejected actions are absent rather than disabled.
Read-only restore and, in `action_required`, Continue from history appear in the
card when eligible. Wording and spacing are illustrative. The composer region
keeps its existing scroll owner, safe area and touch targets. Maps to
AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.1 to .3.

Task 03 shows an existing badge on more tasks; its layout does not change.

## Tests

Each task starts from a failing regression at its boundary: the ACP wire (01),
lifecycle launch and replay (02), the watch source and GitLab store (03), and the
recovery hooks (04). Existing tests that encode the defect are corrected, not
duplicated.

## E2E tests

- Tasks 01 and 02: none. The defects sit behind provider wire traffic, which the
  adapter and lifecycle tests drive directly.
- Task 03: extend the review-watch desktop spec and add one phone badge check.
- Task 04: extend the existing desktop and phone dynamic fallback specs.

## Work orders

- [x] [Task 01: Settle a refused agent-started turn](task-01-refused-agent-turn.md)
- [x] [Task 02: Offer v2 on prepared workspaces and replay on/off selects](task-02-protocol-and-option-replay.md)
- [x] [Task 03: Link review-watch tasks to their merge request](task-03-review-watch-link.md)
- [x] [Task 04: Let the route own its recovery actions](task-04-route-owned-actions.md)

## Verification results

Implemented. Each regression failed before its fix. The unfixed web build showed
Resume next to the route notice in the browser, which confirms #6165. The four
affected Go packages, 175 recovery component tests, typecheck, changed-file Go
lint, web, harness, specification and architecture lint, and the desktop and
phone browser specs pass. Commands and results are in the work orders.

Design evidence at `328a38018f`, in a disposable worktree: the Task 01 wire test
failed before the change and the `acpv2` package passed after it. With the Task
02 protocol change, only the `TestLocalACPSelection` assertion for the old
behavior failed among the selected lifecycle tests. The option conversion and
Tasks 03 and 04 rest on source tracing.

## Risks

- Prepared workspaces start offering v2. The v1 fallback runs before session
  operations and remains the safety net.
- A wrong route-state list could hide the only working action. Task 04 keeps
  `retrying` actions and tests every state.
- Open PR #6184 edits nearby ACP v2 files and PR #6185 edits GitLab watch code.
  Rebase and rerun the affected task checks if either merges first.
