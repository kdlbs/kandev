---
created: 2026-12-31
status: implemented
requirements:
  - REQ-PLATFORM-ROLLOUT-001
  - REQ-TASKS-CLARIFICATION-UNANSWERED-001
  - REQ-UI-INBOX-TRIAGE-001
  - REQ-UI-INBOX-TRIAGE-002
  - REQ-UI-INBOX-TRIAGE-003
  - REQ-UI-INBOX-TRIAGE-004
  - REQ-UI-INBOX-TRIAGE-005
system_design:
  - ../../specs/platform/system-design/runtime-control-rollout.md
  - ../../specs/integrations/system-design/inbox-pr-attention.md
  - ../../specs/tasks/system-design/clarification-active-lifecycle.md
  - ../../specs/ui/system-design/inbox-triage.md
legacy_specs: []
---

# Implementation Plan: Inbox triage

## Overview

Turn Inbox off by default in production, then rebuild it as one compact list of
everything that waits for the operator, with actions in each row and a separate
Updates tab. Order 01 can ship alone. Orders 02 to 08 build the new Inbox behind
the same flag.

## Scope

### In scope

- The production default, its tests, and public notices.
- One backend read for questions, permissions, held recoveries, failed tasks,
  and unanswered questions, combined with the existing pull request read.
- A grouped list, quick answers, snooze for every type, Ask agent to fix,
  keyboard control, and Updates, on desktop and phone.

### Out of scope

- A tool that lets agents post their own Inbox items.
- GitLab, several workspaces in one list, and notifications.
- Turning the default on again. That is a separate decision after use.
- Publication is deferred to the assigned PR step.

## Technical approach

Follow the [design](../../specs/ui/system-design/inbox-triage.md).

1. Change one profile value (order 01).
2. Add `internal/inbox`, which composes existing repository queries, then hidden
   state keyed by item revision (orders 02 and 03).
3. Replace the Needs-you and Failed web state with one slice and one count, and
   rebuild the page on a shared row (order 04).
4. Reuse the permission answer component, late answers, and message admission for
   row actions (orders 05 and 06).
5. Reuse the session read cursor for Updates (order 07).

The pull request read stays separate because it has its own health and retry. No
stored Inbox item table is added: items are derived from their sources, so they
cannot become stale.

This plan replaces order 01 of the
[runtime control rollout](../runtime-control-rollout/plan.md) and delivers Task 02
of the [unanswered clarification inbox](../clarification-unanswered-inbox/plan.md).

## UI mocks

The user reviewed mocks of these views. By the user's choice, the mock source
and images are not committed. The table and the structure below are the contract.

| View | Shows | Criteria |
| --- | --- | --- |
| UI-01 | Needs you on desktop, before and after | AC-UI-INBOX-TRIAGE-001.1 to 001.5, 002.1 to 002.7, 004.1 |
| UI-02 | Needs you on a phone, before, after, and row menu | AC-UI-INBOX-TRIAGE-001.6, 003.1 |
| UI-03 | Expanded rows, Ask agent to fix states, row menu | AC-UI-INBOX-TRIAGE-001.4, 002.5, 003.1, 003.3, 004.2, 004.3 |
| UI-04 | Updates, Snoozed, nothing waiting, one source unavailable | AC-UI-INBOX-TRIAGE-001.7, 002.4, 003.4, 005.1 to 005.4 |

Required structure: group order, equal answer options, one visible main action on
a phone, and the tab order. Exact spacing, icons, and wording are illustrative.

## Tests

- Go tests cover sources, order, revisions, access, and both databases.
- Vitest covers state, count, tabs, message building, and keys.
- Existing Inbox tests are updated where the contract changed, not duplicated.

## E2E tests

Each web order has a desktop spec and a `mobile-*` spec. Order 08 owns the
integrated journey. The highest risk is a count that disagrees with the list on a
second client, and the second is a repeated message to an agent.

## Work orders

- [x] [Task 01: Turn Inbox off by default in production](task-01-default-off.md)
- [x] [Task 02: Add one workspace Inbox read](task-02-inbox-read.md)
- [x] [Task 03: Snooze and dismiss every item type](task-03-hidden-items.md)
- [x] [Task 04: Rebuild the Needs you page](task-04-needs-you-page.md)
- [x] [Task 05: Answer permissions and unanswered questions in the row](task-05-inline-answers.md)
- [x] [Task 06: Ask the agent to fix a pull request, and add keyboard control](task-06-ask-agent-and-keyboard.md)
- [x] [Task 07: Add the Updates tab](task-07-updates.md)
- [x] [Task 08: Verify the complete Inbox and update public docs](task-08-integrated-journey.md)

Order 01 and order 02 are independent. Orders 03 to 07 run in sequence because
they share the Inbox service and row components. Order 08 closes after order 01.

## Verification results

Implementation handoff passed with `action=complete` for merge base
`29c5a4233e15ef4024900e69f524e51ceefc7c7c` and identity
`4a9109548cb5e7580b122a26c47e7bea50acf7d9795c772899334a6c92e42327` on PR
head `83325aff922137d5d0f4f8290cfd57f15cf6e886`. The check ran on an isolated
candidate without `.changelog/pr-6579.json`, release metadata outside the plan
inputs that passed separate validation.
All eight work orders and 26 scenarios have current passing receipts. Focused
backend and frontend tests, localization checks, desktop and phone E2E, and
the PostgreSQL 17 permission-query case passed.

Code review then found five defects in primary-session targeting, Updates
exclusions, partial load failures, accepted ask state, and split-task revisions.
Their fixes changed the system design, so the receipts above predate the current
design and need renewal and an independent review.

## Risks

- Production users without a saved choice lose the Inbox entry when they upgrade.
  The notice must explain how to turn it on.
- Answering a question after restart could reach delivery before silent restore
  rebuilt the agent conversation and return a generic HTTP 500. Work orders 09–10
  in [open-bug-batch](../open-bug-batch/plan.md) wait before claiming the answer,
  keep the question pending when restore fails, and return typed retry guidance.
- More item types make the count larger. Snooze and the two groups limit this.
