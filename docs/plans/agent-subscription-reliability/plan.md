---
created: 2026-12-26
status: in_progress
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-001
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-002
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
  - ../../specs/tasks/system-design/agent-subscription-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Agent Subscription Reliability

## Overview

Implement the four approved architecture corrections on PR 6188: explicit
observation versus blocking waits, acyclic blocking dependencies, automatic
transient-delivery recovery and an honest coalesced-notification contract.
Ship modes end to end first, then recoverable notifications and the shared
journey. Task 01 proves migration/concurrency locally before Task 02 starts;
Task 02 owns hosted PostgreSQL evidence at final integrated completion. The user approved recommendations on 2026-12-26; this package is the
repository-required design checkpoint, not evidence that they are implemented.

## Scope

### In scope

- Existing-row wait migration, new-row observe default, atomic mode/event upsert.
- Workspace-serialized dependency traversal including task membership.
- Bounded retry ownership, persistence and restart; mode/retry visibility.
- Coalescing, replay bounds, public guidance and focused integrated evidence.

### Out of scope

- Change-request events and plugin sources remain deferred as in the
  [initial package](../agent-subscriptions/plan.md).
- Event ledger, exactly-once delivery, UI subscription creation or mode editing.

Publication is deferred to the assigned PR step. Preserve the already-tested
Unicode response-bound, history ordering and deleted-subscriber cleanup fixes.
The first work order was implemented by GPT-6.1 Terra/high. The user then
asked the primary agent to take over implementation of the second work order
and complete the review without further delegation.

## Technical approach

Use `AgentSubscription.Mode`, the existing repository admission transaction,
`HasAgentSubscriptionSettlementBlocker`, existing occurrence JSON and the
orchestrator lifecycle queue. Keep task/session identity and workspace fencing.
The lifecycle companion design is authoritative for the new contract; main
subscription and MCP designs are synchronized to it. Reuse row primitives,
revisioned updates, localization and existing managed E2E helpers. No new
transport, graph service or generalized scheduler is needed.

Compatibility: structured and passthrough sessions share mode admission and
must both pass retry-fence tests. SQLite is the local transaction proof;
PostgreSQL 16/18 requires hosted test-level proof. Unsupported target kinds
remain rejected. Mock-agent browser tests do not establish hosted-agent behavior.

## ASCII UI preview

UI-01 modes and UI-02 retries:

```text
Desktop / Subscriptions panel
Watching | Watched by | History
Worker A  [Observing]  settled             [Remove]
Worker B  [Waiting]    failed              [Remove]
  Retrying delivery - next retry 14:32

Phone / full-height task view, 375px
< Back       Subscriptions
Watching | Watched by | History
Worker B                    [Waiting]
failed
Delivery delayed - retrying
[Remove]                     (44px)
```

Keep the current panel entry, tabs and confirmation. Secondary text wraps;
no horizontal scroll. Pending without a recipient uses Pending instead of a
failure label. Recovery removes the retry line. Mode badges use localized
text; bell count still includes both modes. Empty/loading/error states retain
the existing layout.

## Tests

Task 01 owns migration, concurrent graph admission, atomic upsert, settlement,
MCP budgets and mode read/render tests. Task 02 owns retry timing/restart,
transport cancellation fences, supersession, bounded replay and live retry
projection. Exact test methods and commands are in the work orders; extend
existing cases before adding a distinct regression. All modified acceptance
criteria are mapped there. Implementation and verification are in progress.

## E2E tests

`subscriptions-panel.spec.ts` (chromium) and `mobile-subscriptions-panel.spec.ts`
(mobile-chrome) cover modes and retry presentation. `agent-subscriptions.spec.ts`
and `mobile-agent-subscriptions.spec.ts` use the real backend and mock agent
for persisted subscription-to-wake/removal behavior. Task 02 owns the integrated
run and union of contributor inputs; fixture-only retry UI is labeled explicitly.

## Work orders

- [ ] [Task 01: Explicit observation and acyclic waits](task-01-modes-and-cycles.md)
- [ ] [Task 02: Recoverable coalesced notifications](task-02-recoverable-notifications.md)

## Verification results

Design checkpoint: `plan.py handoff --phase plan --json` returned `action=ready`;
`list-docs.py validate` validated 527 decisions and 2465 specifications;
`lint-spec-files.py --all` and `git diff --check` passed. Local implementation
evidence now covers the mode/cycle/retry race suites, desktop/phone journeys,
static checks and Docker PostgreSQL 16.16/18.7 tests. Prior review evidence
remains in the initial package and does not prove new modes or retry behavior.
The prior candidate's PostgreSQL 18 CI failed in launcher preflight
(`TestOfflineRecoveryPostgresFence/exclusive-commit`); the new candidate still
needs its own non-skipped hosted database evidence. Local Docker runs are
supplementary and do not satisfy that requirement.

## Risks

- Legacy waits remain blocking, including pre-existing cycles; users can remove
  or downgrade them. New admission prevents adding another cycle.
- Queue acceptance and occurrence updates are separate durable operations;
  recovery must reuse existing identity fences on both sides of that boundary.
- Hosted PostgreSQL evidence can block implementation completion; it is not
  waived or moved to a later gate. No CI rerun or publication is requested here.
- The initial package's existing result receipts become stale where the
  approved contract changes inputs. Preserve history and refresh affected proof.

## Scheduling decision (2026-12-26)

The original planner moved the hosted PostgreSQL scenario from Task 01 to
Task 02's integrated completion gate after the implementer identified the
external bottleneck. Early local migration and graph-race checks stay in
Task 01. The same hosted cases, candidate identity and non-skipped reports
remain required at Implement; this is neither a phase deferral nor a waiver.
The primary agent owns the second work order and final review.

## Rebase checkpoint (2026-12-27)

Rebased the reviewed changes onto `8999931fd77f580b8f8fae75fd9012e868e2348c`.
The rebase changed shared inputs, so pre-rebase receipts remain historical.
Task 01 was reopened to refresh affected evidence, and Task 02 still requires
hosted PostgreSQL reports for the rebased candidate. The migration manifest
retains both main's expectations and the subscription mode column check.

## Watch entry point follow-up (2026-12-30)

[Composer watch chip](../subscription-watch-chip/plan.md) now owns the pending
005.7 presentation change and 005.11–005.13. Earlier bell/tab scenarios and
receipts describe the prior UI; they do not prove the composer chip. Preserve
those historical results. New focused desktop/phone and live-journey evidence
belongs to the follow-up package; existing backend obligations are unchanged.
