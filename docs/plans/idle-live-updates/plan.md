---
created: 2026-12-30
status: complete
requirements:
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-001
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-002
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-003
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-004
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-005
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-006
system_design:
  - ../../specs/platform/system-design/idle-live-updates.md
legacy_specs: []
---

# Implementation Plan: Idle Live Updates

## Overview

Fix the refresh flicker, make an idle tab quiet, and reduce task page recovery
reads. All work ships in one pull request for
[#6477](https://github.com/kdlbs/kandev/issues/6477).

Sidebar data ownership comes first, because the automation events feed it. Jobs
and task page work are independent. Maintenance progress comes after #6476
merges. The integrated browser check comes last.

## Scope

### In scope

- Pinned shortcuts and automation lists that stay stable during a refresh.
- One automation data owner for each navigation surface.
- Pushed automation changes, and no idle automation or canvas polling.
- Event-first system jobs, with a guard for terminal states.
- Event-started maintenance progress.
- Slower transcript, environment, and session state recovery reads.
- Signals that close the delays which the slower reads would add.
- One pull request read when a chat opens, without retries after a success.

### Out of scope

- Integration health, settings, inbox, Office, and plugin polls. They are slow,
  page-scoped, or already pause when hidden. #6477 keeps the inventory.
- Pushing each automation run status change, except a run that opens or closes through its task.
- A generic subscription or revision protocol.
- Publication is deferred to the assigned PR step.

## Technical approach

One rule applies: an event starts a refresh, a timer runs only during active work
or after a failure, and a reconnect or foreground return reads once.

| Area | Change |
| --- | --- |
| Shared hooks | `use-live-refresh.ts` skips hidden documents. New `hooks/use-reconnect-refresh.ts` |
| Navigation | `useSidebarLayoutNavigation` owns the data. `AutomationsSection` and `MobileAutomationsSection` take props |
| Automation events | `automation.changed` from `automation.Service`, forwarded by `automation_notifications.go` |
| Jobs | `useSystemJob` cadence and an `upsertSystemJob` terminal guard |
| Maintenance | Registry change callback, content-free event, query invalidation |
| Task page | New intervals in three existing owners. The composer stops forcing the 3-second environment read |
| Missed updates | Environment recheck, task-following run subscriber |
| Pull requests | `task-pr-sync-resource.ts` retries failures only |

This is the simplest sufficient approach. It adds three events and one hook, and it
reuses the existing HTTP endpoints, broadcaster, debounce, and foreground hook. It
needs no snapshot protocol, because the gateway already closes a connection that
loses a semantic event.

### UI and phone parity

Pinned items no longer flash. QA of the running app added three small states:

- A deleted automation's page says that it no longer exists and links to the list.
- The desktop automation list shows an unknown status when activity is not known.
- Phone rows show a short "Unknown" when an alert already explains the failure.

There is no other layout or control change, so there is no ASCII preview. Phone navigation uses the same owner
in `mobile-sidebar-layout-navigation.tsx` and gets the same checks.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.2, 001.3 | `use-live-refresh.test.ts`, `use-reconnect-refresh.test.ts` |
| 001.4 | `automation-definition-refresh.integration.test.tsx` |
| 002.1–002.3 | `use-sidebar-shortcut-catalog.test.ts`, `use-shortcut-activity.test.ts`, `use-workspace-automations.test.ts`, `use-automation-summaries.test.ts` |
| 003.1–003.3 | `internal/automation/changed_test.go`, `automation_notifications_test.go`, `automation-runs.test.ts` |
| 003.4 | `handlers_runs_test.go`, `automation-detail-page-polling.test.tsx` |
| 004.1–004.3 | `use-system-jobs.test.ts`, `system-slice.test.ts` |
| 004.4 | `progress_test.go`, `use-maintenance-progress.test.ts` |
| 003.5 | `internal/automation` subscriber test |
| 005.5 | `use-executor-environment-availability.test.ts`, `chat-input-area.test.tsx` |
| 006.1, 006.2 | `task-pr-sync-resource.test.ts`, `use-task-pr.test.tsx` |
| 005.1–005.4 | `use-session-messages.live-refresh.test.tsx`, `environment-live-resource.test.ts`, `use-executor-environment-availability.test.ts`, `session-state-reconciler.test.ts` |

## E2E tests

| Criteria | File | Project |
| --- | --- | --- |
| 001.1, 002.1, 003.1, 003.2 | `tests/layout/idle-live-updates.spec.ts` | `chromium` |
| 001.1, 002.1, 003.1 | `tests/layout/mobile-idle-live-updates.spec.ts` | `mobile-chrome` |
| 005.1 | `tests/chat/hidden-running-backfill.spec.ts` | `chromium` |
| 003.5 | `tests/layout/idle-live-updates.spec.ts` | `chromium` |
| 006.3 | `tests/pr/pr-detection.spec.ts` | `chromium` |

The idle check counts requests for 60 seconds with the same fixture on `main` and
on the branch. Record both numbers in Verification results and in the PR. This
gives #6477 its measured before and after rate.

## Work orders

- [x] [Task 01: Stable, shared navigation data](task-01-navigation-data.md)
- [x] [Task 02: Pushed automation changes](task-02-automation-events.md)
- [x] [Task 03: Event-first system jobs](task-03-system-jobs.md)
- [x] [Task 04: Lighter task page recovery](task-04-task-page-recovery.md)
- [x] [Task 05: Event-started maintenance progress](task-05-maintenance-progress.md)
- [x] [Task 06: Idle request check](task-06-idle-request-check.md)
- [x] [Task 07: Event-first pull request discovery](task-07-pull-request-discovery.md)
- [x] [Task 08: Signals for stopped environments and reopened runs](task-08-loss-and-stop-signals.md)

Order: 01, then 02. 03 and 04 can run at any time. 07 and 08 can
run at any time. 06 runs last. 05 needs
#6476 on `main` and does not block the others.

## Verification results

60-second desktop idle measurements with the same pinned canvas and automation
fixture and one settled `/e2e:simple-message` chat. The branch sends no automation,
canvas, or pull request sync requests while idle.

**Before — base `1e9e5bc4f2` (10 commits before the PR merge base `9d1780ff19`), 60s**

| Page | HTTP total | WebSocket request total |
| --- | ---: | ---: |
| workspace `/?workspaceId=...` | 16 | 17 |
| chat `/t/:id` | 35 | 24 |

**After — final branch code, 60s**

| Page | HTTP total | WebSocket request total |
| --- | ---: | ---: |
| workspace `/?workspaceId=...` | 3 | 0 |
| chat `/t/:id` | 5 | 0 |

Branch workspace HTTP: `GET /api/v1/agent-update/status` x1,
`GET /api/v1/clarification-inbox` x1, `GET /api/v1/github/inbox-attention` x1.
Branch chat HTTP: the same three x1 each and
`GET /api/v1/tasks/:id/environment/live` x2. The slow inbox timers can add up to two
workspace reads, depending on where they fall in the window. Base workspace HTTP: `GET /api/v1/agent-update/status`
x1, `GET /api/v1/clarification-inbox` x2, `GET /api/v1/github/inbox-attention`
x2, `GET /api/v1/system/database/maintenance` x5,
`GET /api/v1/workspaces/:id/canvases` x6; WebSocket: `automation.list` x11,
`automation.summaries` x6. Base chat HTTP: `GET /api/v1/agent-update/status`
x1, `GET /api/v1/clarification-inbox` x1,
`GET /api/v1/github/inbox-attention` x1,
`GET /api/v1/system/database/maintenance` x6,
`GET /api/v1/tasks/:id/environment/live` x20,
`GET /api/v1/workspaces/:id/canvases` x6; WebSocket: `automation.list` x12,
`automation.summaries` x6, `github.task_pr.sync` x6.

In a browser check that dropped one chat change on an open connection, the revision
check repaired the chat after 2.3 to 5.9 seconds in five runs.

## Risks

- **Missed automation write path.** A change that does not publish stays hidden
  until a foreground return, reconnect, or navigation. Task 02 tests each path.
- **Slower mid-turn repair.** The revision check repairs an open chat in about six
  seconds. If that recovery fails, the 30-second read is the bound. The diagnostic
  shows how often this happens.
- **Environment stops while no agent is connected.** The next prompt or the
  30-second read finds it.
- **Later pull request discovery.** A pull request that opens just before the chat
  can appear one server poll interval later than before.
- **#6476 not merged.** If it is still open when the other orders are done, move
  Task 05 to a follow-up instead of delaying this pull request.
