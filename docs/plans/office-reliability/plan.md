---
created: 2026-12-13
status: completed
requirements:
  - REQ-OFFICE-INBOX-001
  - REQ-OFFICE-TASKS-001
  - REQ-OFFICE-DASHBOARD-001
  - REQ-OFFICE-LIVE-UPDATES-001
  - REQ-OFFICE-ROUTINE-WIRE-002
  - REQ-OFFICE-ROUTINE-STATUS-006
  - REQ-OFFICE-AGENT-CHAT-001
  - REQ-OFFICE-AGENT-CHAT-002
  - REQ-OFFICE-TASKLESS-001
  - REQ-OFFICE-ROUTINE-STATUS-002
  - REQ-OFFICE-AGENTS-001
  - REQ-OFFICE-REVIEW-AUTHOR-EXCL-002
system_design:
  - ../../specs/office/system-design/inbox-approval-defaults.md
  - ../../specs/office/system-design/tasks-02.md
  - ../../specs/office/system-design/run-observation.md
  - ../../specs/office/system-design/live-updates-01.md
  - ../../specs/office/system-design/routine-wire-contract.md
  - ../../specs/office/system-design/routine-status-gating.md
  - ../../specs/office/system-design/agent-chat.md
  - ../../specs/office/system-design/taskless-run-sessions.md
  - ../../specs/office/system-design/agents-01.md
  - ../../specs/office/system-design/review-author-provider-exclusion.md
legacy_specs: []
---

# Office reliability and usability

## Overview

Make Office safe to supervise from task creation through delegated work and recurring checks. The [QA record](qa.md) separates reproducible defects from intermittent failures and passing controls. Office owns the approval rules, wakeups and live views. Shared task and workflow services remain responsible for their normal session and transition boundaries.

## Scope

Prioritize skill and completion gates, Advanced sends, headline counts and schedule saves. Then reconcile live activity, clarify agent setup and make phone controls usable. Isolate the intermittent cases without changing policy on the strength of a timeout.

Excluded are a new Chief of Staff role, broader agent grants, new webhook infrastructure, retroactive review of historic work, changing the five-minute cadence, and unattended deployment. No direct scheduler bypass is permitted.

## Technical approach

Keep the current task comment pipeline and the current user decision identity. Read approval settings at the protected operation. Reconcile mounted views from authorized server projections, keyed to workspace and resource. Separate workflow state, session presence and routine dispatch. Preserve old schedules on invalid edits and offer Pause. Reuse Office primitives and i18next across supported locales. Update affected public Office guides and screenshots alongside the behavior.

## Work orders

| Wave | Deliverable | Depends on |
| --- | --- | --- |
| 1 | [01 Keep agent skill proposals pending](task-01-skill-approval.md) | None |
| 1 | [02 Apply workspace review to new tasks](task-02-human-review.md) | None |
| 1 | [03 Deliver Advanced messages through Office](task-03-advanced-send.md) | None |
| 1 | [04 Count in-progress cards consistently](task-04-dashboard-count.md) | None |
| 1 | [05 Prevent misleading schedule saves](task-05-schedule-save.md) | None |
| 1 | [07 Clarify agent setup and mobile navigation](task-07-agent-navigation.md) | None |
| 1 | [09 Isolate chat restart and reviewer routing failures](task-09-recovery-fixtures.md) | None |
| 2 | [06 Refresh agent activity and delegated work](task-06-live-delegation.md) | 04-dashboard-count |
| 2 | [08 Make the Advanced workbench usable on phones](task-08-phone-workbench.md) | 03-advanced-send |

Start with 01 through 05. For orders 01 and 02 add mobile inbox coverage to the corresponding existing mobile task cases, exercising actual decisions rather than seeded labels. Orders 07 and 09 can proceed independently. Order 06 extends the projection verified in 04. Order 08 uses the composer from 03. Wave numbers express dependencies only. No delegation is implied.

## ASCII UI preview

The action order, recipient, state distinctions, readable names and recovery paths are required. Wording and spacing are illustrative. Keep the desktop workbench docked. On phones use the existing task picker sheet pattern for sections, a fixed title, one scroll owner and safe-area-aware controls with 44 px touch targets. Restore focus after dismissal. Compare each view at 1280, 375 and 360 px with keyboard and touch.

### UI-01 Keep agent skill proposals pending

```text
Inbox > Skill change
Before   receipt   Approved immediately
After    receipt   Pending   [Review]
Review   Author and changes   [Reject] [Approve]
Error    Version changed. Review the latest proposal.
```

Check the mapped acceptance criteria in [order 01](task-01-skill-approval.md). Use the same order on phones, stacking actions under the label.

### UI-02 Apply workspace review to new tasks

```text
Task > In Review
Before   Approvers   Add approver
After    Approvers   You - pending   [Review]
Review   [Request changes] [Approve]
Blocked  Awaiting your approval
```

Check the mapped acceptance criteria in [order 02](task-02-human-review.md). Use the same order on phones, stacking actions under the label.

### UI-03 Deliver Advanced messages through Office

```text
Task > Advanced > Agent
Before   [Send] > Failed to send message to agent
After    To Chief of Staff  [Message] [Send]
         Queued > Working > Reply
Paused   Retained draft    [Retry when active]
```

Check the mapped acceptance criteria in [order 03](task-03-advanced-send.md). Use the same order on phones, stacking actions under the label.

### UI-04 Count in-progress cards consistently

```text
Home > Workspace totals
Before   0 Tasks In Progress    1 open
After    2 Tasks In Progress    1 open
         0 running agents
```

Check the mapped acceptance criteria in [order 04](task-04-dashboard-count.md). Use the same order on phones, stacking actions under the label.

### UI-05 Prevent misleading schedule saves

```text
Routines > Weekly report
Before   Webhook   [Save] > Cron remains active
Desktop  Cron [     ]  Monday 09:00 UTC still active  [Pause]
Phone    Weekly report
         Monday 09:00 UTC still active
         Enter a schedule or pause   [Pause]
Paused   Schedule retained   [Resume]
```

Check the mapped acceptance criteria in [order 05](task-05-schedule-save.md). Phone layout uses one scrolling body with reachable actions.

### UI-06 Refresh agent activity and delegated work

```text
Home > Agents            Parent > Sub-issues
Before  CEO Never run    No sub-issues
After   CEO Heartbeat    KAN-2  CEO  Working
        [View run]       [Open task]
Chat    Worker result    [Open task]
```

Check the mapped acceptance criteria in [order 06](task-06-live-delegation.md). Use the same order on phones, stacking actions under the label.

### UI-07 Clarify agent setup and mobile navigation

```text
Desktop  New Agent > Chief of Staff  [Assistant]  Reports to CEO
         CEO already assigned.    [Create Agent]
Phone    Chief of Staff
         [Permissions v]   [Save]
         Assign tasks       [On]
         No runs yet. Assign a task.
         Dec 1     Dec 7     Dec 14
```

Check the mapped acceptance criteria in [order 07](task-07-agent-navigation.md). Phone layout uses one scrolling body with reachable actions.

### UI-08 Make the Advanced workbench usable on phones

```text
Desktop  Agent and chat | Files / Changes
                        | Terminal
Phone    KAN-3   [Simple]
         [Agent v]  > Files, Changes, Terminal
         Conversation
         [Message]  [Send]
```

Check the mapped acceptance criteria in [order 08](task-08-phone-workbench.md). Phone layout uses one scrolling body with reachable actions.

## Tests

Each order includes a root-relative verification block and specific failure cases. Test authorization through the signed path as well as browser actions. Verify fresh reads after writes, replay, restart and conflicting updates. Keep database changes portable across supported stores. Use distinct marker strings for instructions, the skill body, task and later message.

## E2E tests

Run the order's targeted Playwright checks, then these integrated suites sequentially from the repository root after implementation.

```bash
(cd apps/web && pnpm e2e:run tests/office/)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/office/)
(cd apps/web && pnpm e2e:run --project routing tests/office/)
```

Keep a dashboard open in a second page during assignment and delegation. Wait on observed events and match task, agent, run and session identities. For the heartbeat match causation IDs, observe agent completion, a suppressed slot and a fresh session after resume. Treat provider simulation and live model checks as separate evidence.

## Verification results

Implemented the nine work orders on 13 December 2026. Backend unit tests, the Office Vitest suite, the web typecheck, and specification validation pass. Browser Playwright suites were not executed in this environment; no product decision remains open. QA baseline results below remain the before-fix evidence.

## Risks and open questions

The first-run timeouts have no proven common cause. Preserve diagnostics before retrying. No product decision blocks this package. The proposed handling for unsupported trigger changes is explicit rejection with Pause available. This preserves existing schedule semantics.

## Contract index

- [REQ-OFFICE-INBOX-001](../../specs/office/requirements/inbox.md) and [design](../../specs/office/system-design/inbox-approval-defaults.md)
- [REQ-OFFICE-TASKS-001](../../specs/office/requirements/tasks.md) and [design](../../specs/office/system-design/tasks-02.md)
- [REQ-OFFICE-DASHBOARD-001](../../specs/office/requirements/dashboard.md) and [design](../../specs/office/system-design/run-observation.md)
- [REQ-OFFICE-LIVE-UPDATES-001](../../specs/office/requirements/live-updates.md) and [design](../../specs/office/system-design/live-updates-01.md)
- [REQ-OFFICE-ROUTINE-WIRE-002](../../specs/office/requirements/routine-wire-contract.md) and [design](../../specs/office/system-design/routine-wire-contract.md)
- [REQ-OFFICE-ROUTINE-STATUS-006](../../specs/office/requirements/routine-status-gating.md) and [design](../../specs/office/system-design/routine-status-gating.md)
- [REQ-OFFICE-AGENT-CHAT-001](../../specs/office/requirements/agent-chat.md) and [design](../../specs/office/system-design/agent-chat.md)
- [REQ-OFFICE-AGENT-CHAT-002](../../specs/office/requirements/agent-chat.md) and [design](../../specs/office/system-design/agent-chat.md)
- [REQ-OFFICE-TASKLESS-001](../../specs/office/requirements/taskless-run-sessions.md) and [design](../../specs/office/system-design/taskless-run-sessions.md)
- [REQ-OFFICE-ROUTINE-STATUS-002](../../specs/office/requirements/routine-status-gating.md) and [design](../../specs/office/system-design/routine-status-gating.md)
- [REQ-OFFICE-AGENTS-001](../../specs/office/requirements/agents.md) and [design](../../specs/office/system-design/agents-01.md)
- [REQ-OFFICE-REVIEW-AUTHOR-EXCL-002](../../specs/office/requirements/review-author-provider-exclusion.md) and [design](../../specs/office/system-design/review-author-provider-exclusion.md)

## Static-review remediation

Five review findings were fixed after the first implementation pass.

- Skill imports now pass the authenticated caller into URL, repository, local and user-home importers before persistence. Each row uses the gated creation path, authorship is stored even when review is off, and a failed approval insert rolls back the row.
- Skill decisions carry the reviewed workspace, state and full base revision. Approval applies conditionally in one SQL update, so a human rename or description edit cannot be reverted by a stale proposal.
- Approval decisions apply their side effect while the row is still pending, then commit the terminal status with a compare-and-swap. Failed applications remain pending and retry safely; competing decisions cannot overwrite the winner.
- Advanced comments validate and persist the admitted session and recipient. Wake dispatch targets that binding instead of a later reassignment.
- Comment replay is checked before mutable recipient state. Identical retries return the committed comment, mismatched reuse conflicts, and concurrent retries insert exactly one row and dispatch one wake.

Regression coverage was added for import gating, stale skill revisions, failed and competing approval decisions, replay after reassignment, stale sessions, submission-ID reuse and concurrent retries.
