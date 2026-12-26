---
created: 2026-12-25
status: implemented
requirements:
  - REQ-EXECUTORS-TASK-STATUS-001
system_design:
  - ../../specs/executors/system-design/task-status-indicators.md
legacy_specs: []
---

# SSH status during task launch

## Overview

Keep the SSH indicator accurate while a new task starts in the same window.
One work order covers the shared status reader and its desktop and phone views.
The executor system owns [indicator freshness](../../specs/executors/requirements/task-status-indicators.md).
The [design](../../specs/executors/system-design/task-status-indicators.md#ssh-startup-and-recovery)
extends the existing [indicator implementation](../sidebar-executor-status/plan.md).

## Evidence and scope

On Rusty at `53e9dccbfb7f`, the first normal launch displayed running.
On the second launch, hovering as the row appeared joined a pending read.
Two successful replies reported `CREATED` without SSH metadata. The sidebar
cached that result as fresh. The summary interpreted missing state as
“Executor environment is unavailable.” A later session read reported a running
agent. The open tooltip stayed wrong for at least 16 seconds after startup.
Hovering again corrected it. The real SSH target ran Kandev's mock agent.

Only a separate simulated loss of one outgoing status request produced the
red badge, both warnings and a new check time after ten seconds. The browser
created that timestamp. The original reporter's exact failure remains unknown.

### In scope

- Recover incomplete SSH reads without another interaction, including in an
  unselected task row. Keep the existing desktop tooltip and touch drawer.
- Distinguish a browser read failure from a negative runtime result.

### Out of scope

SSH transport, host monitoring, agent recovery, session lifecycle, task-page
controls, new APIs, persistence and other executor policies stay unchanged.

## Technical approach

In `apps/web/hooks/domains/session/remote-executor-status-resource.ts`, classify
the reply before updating the entry's freshness. Pass a per-settlement delay
to `createRemoteExecutorStatusRefresh` in `remote-executor-status-refresh.ts`.
Use the current shared timer and promise. The task page already retries its
own reads in `use-session-resumption.ts`, but a task list can exist without
that page. Keep the indicator independent of page selection.

In `apps/web/components/task/remote-cloud-tooltip.tsx` and
`remote-executor-task-status-summary.tsx`, use one interpretation of the
SSH result for the glyph and text. Reuse localized loading, unknown and
safe error strings. Preserve the existing layout and dismissal behavior.

| Input | Treatment | Proof |
| --- | --- | --- |
| SSH WebSocket, exact task and session | Bounded retries for startup and timeout. Preserve checked failures. | Fake clock, Rusty |
| Other WebSocket executors | Existing schedule and Sprite publication | Resource tests |
| Kubernetes HTTP | Existing projection, fields and schedule | Existing desktop and phone tests |
| External status or invalid scope | No automatic read. Preserve external facts or invalid fallback. | Component and resource tests |

## ASCII UI preview

UI-01. Desktop sidebar or Kanban, hover or focus. AC .1, .2, .3, .5 and .6.

```text
Before, early hover              After, same open tooltip
Task [SSH]                       Task [SSH]
  SSH Loopback                     SSH Loopback
  Status  Executor environment     Status  Loading status...
          is unavailable.               -> running
                                   Last check  just now
```

UI-02. Phone task switcher, tap the SSH glyph. AC .4, .5 and .6.

```text
Tasks stay behind the drawer
+----------------------------------+
| SSH Loopback                 [X] |
| SSH   127.0.0.1                  |
| Status       Loading status...   |
|           -> running             |
| Last check   just now            |
+----------------------------------+
```

Both views replace the status in place. The arrow shows time, not a control.
Show the check row only with a real timestamp. During a browser read failure,
both surfaces use the following rows with a neutral glyph.

```text
Status   Unknown
Error    Remote executor status is unavailable.
```

Keep a confirmed disconnect visible. Required structure uses the anchored
desktop tooltip and the existing short phone drawer with fixed header, one
scrolling body and safe-area clearance. Preserve the 44 px tap target, close
action and focus return. Host names and spacing are illustrative.

## Tests

In `remote-executor-status-resource.test.ts`, add “rechecks an incomplete SSH
launch shared by two consumers” for AC .1, .2 and .5. Extend transport coverage
with “distinguishes an SSH timeout from a checked failure” for AC .6.
Exercise both presentations in `remote-cloud-tooltip.test.tsx` and retain
real primitive checks for AC .3 and .4.

## E2E tests

The [work order](task-01-recover-ssh-status.md#verification) owns the real SSH
same-window launch, separate simulated loss and phone disclosure checks.
Use the existing Chromium and mobile-chrome Kubernetes task environment
specs for shared timer and disclosure compatibility only. In both projects,
the SSH task status tests simulate a pending reply and timeout for an
unselected task. The Rusty run verifies the actual executor separately.

## Work orders

- [x] [Task 01. Recover SSH status during launch](task-01-recover-ssh-status.md)

## Verification results

The focused tests and managed desktop and phone checks passed. On Rusty,
the real SSH executor reported running in the open disclosure. A separate
simulated timeout recovered without another gesture. See the [work order](task-01-recover-ssh-status.md#results)
for the build procedure, limits and evidence.

## Risks

Extra checks can multiply across rows. Test exact request counts and stop
conditions. A running agent can outlive a broken channel. Keep the runtime
result authoritative even when the agent reports activity.
