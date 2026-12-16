---
created: 2026-12-15
status: completed
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
system_design:
  - ../../specs/tasks/system-design/session-shutdown-recovery.md
legacy_specs: []
---

# Implementation Plan: Session shutdown recovery

## Overview

Make a single stop or deletion survive delayed process cleanup. First prove safe shutdown locally, then propagate the result through session ownership and finally expose it to users.

## Scope

### In scope

Interactive session stop and eligible deletion, bounded automatic cleanup checks, exclusion of concurrent recovery, persistent failure and reconnect UX.

### Out of scope

Prompt cancellation, changing deletion eligibility, deleting task workspaces, task-wide retries, new durable jobs and provider-specific shutdown redesign.

## Technical approach

Follow the [requirements](../../specs/tasks/requirements/session-shutdown-recovery.md) and [design](../../specs/tasks/system-design/session-shutdown-recovery.md). In process/manager.go change waitForProcessExit's missing-group check. Reuse its completion signal and two-second grace. In executor/executor_interaction.go carry scheduleStop completion to authorized interactive callers and correct StopExecution classification. In task_operations.go guard DeleteSession against launch and recovery until commit. Keep session.stop and session.delete, existing stores and schema. Route ordinary SessionsDropdown deletion through useSessionActions. Keep errors localized and reconcile stale membership before Retry.

| Runtime and transport | Target | Behavior and evidence |
| --- | --- | --- |
| OpenCode ACP on standalone agentctl | Execution and owned process group | Bounded local drain, late-drain and unresolved |
| Other adapters sharing process.Manager | Same verified process capability | Preserve adapter grace and cancellation, existing kill-group tests |
| Remote or detached execution | Persisted execution identity | Preserve provider cleanup, interrupted and classification tests. Unknown status blocks deletion |
| Already absent | Authorized session with consistent inventory | Existing settlement rules, stop-result and delete-once |

## ASCII UI preview

### UI-01 Desktop session actions

From the tab menu, preview or dropdown. Current failure toast and proposed replacement shown in order.

```text
Before   Deleting session failed
         Failed to delete session... (internal error)

Pending  OpenCode   Deleting session...    [Resume disabled]
Failure  OpenCode   Could not confirm shutdown.  [Retry]
Success  Codex      [Actions]
```

### UI-02 Phone sessions

From the Sessions list. Keep the list scrollable and the feedback visible after the action menu closes.

```text
< Sessions
  OpenCode
  Stopping session...

  OpenCode
  Could not confirm shutdown.
  [         Retry          ]

  OpenCode    Stopped   [...]
```

The phone blocks show successive states of one row. Use the same verbs on both surfaces. Stop retains the row, delete selects the surviving session or existing empty view. During reconnect show "Checking session status..." with Refresh if offline. Use polite announcements, keyboard access and a full-width touch action. Keep other rows interactive.

## Tests

Paths below are relative to apps/backend/internal. New method names are planned. Use controlled barriers and independent readback instead of timing guesses.

- .1 in agentctl/server/process/manager_killgroup_test.go TestWaitForProcessExit_MissingGroupLateDrain
- .1, .4 in agentctl/server/process/manager_killgroup_test.go TestSessionShutdownPendingCleanup
- .2, .4 in orchestrator/handlers/session_cleanup_failure_test.go TestSessionShutdownStopResult
- .1, .2 in orchestrator/session_delete_contract_test.go TestSessionShutdownDeleteOnce
- .3 in orchestrator/session_delete_contract_test.go TestSessionShutdownLaunchRace
- .3, .4 in orchestrator/session_delete_contract_test.go TestSessionShutdownInterrupted
- .4 in orchestrator/executor/executor_interaction_test.go TestSessionShutdownErrors and handlers/session_cleanup_failure_test.go TestSessionShutdownRefusal
- .5 in apps/web/hooks/domains/session/use-session-actions.test.ts and components/task/mobile/mobile-sessions-section.test.tsx covers pending identity and retry eligibility.

## E2E tests

Run apps/web/e2e/tests/task/session-shutdown.spec.ts on chromium and mobile-session-shutdown.spec.ts on mobile-chrome. Both own slow shutdown (.1, .2, .5), retry original (.4, .5) and reconcile reply (.3, .5). Use real deletion for success and controlled WebSocket faults for failure states.

## Work orders

- [x] [Task 01: Wait for local process cleanup](task-01-reap.md)
- [x] [Task 02: Confirm stop and protect deletion](task-02-ownership.md)
- [x] [Task 03: Show progress and recover in place](task-03-feedback.md)

## Verification results

Completed at revision `f761047a13a9` on base `a238eeaed126` (PR #5946 review correction after the initial delivery refresh). Scenario evidence lives under `~/.cache/kdev-control/runs/session-shutdown-recovery/`. `python3 scripts/plan.py next docs/plans/session-shutdown-recovery --json` reports all three work orders `done`, `action: complete`, and no evidence gaps.

- **Task 01** — `(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agentctl/server/process -run 'Test(WaitForProcessExit|Stop_|SessionShutdown)' -count=1)` passed (`ok`, 7.664s) with `-race`. Backend process code is unchanged since review; focused log covers late-drain under grace without repeat signals and unresolved cleanup preserving owners until verified release.
- **Task 02** — `(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/orchestrator ./internal/orchestrator/executor ./internal/orchestrator/handlers ./internal/agent/runtime/lifecycle -run 'Test(SessionShutdown|DeleteSession|StopSession|StopExecution|StopAgentWithReason)' -count=1)` passed all four packages under `-race` (2.675s / 1.338s / 4.052s / 1.942s). Hook-driven changes only routed lifecycle sentinels through the runtime facade, extracted complexity helpers, removed dead helpers and split shutdown tests into focused files; behavior and assertions are unchanged. Evidence covers stop completion, delete-once, launch races, interrupted persisted inventory, refusal classification, expected queue-incarnation + execution identity validation under admission claims, and persisted runtime absence verification before execution-less settlement. Backend commands used `GOENV=/dev/null GOFLAGS=` to bypass unrelated workspace Go build-lock contention only.
- **Review correction evidence** — Refreshed backend race run in `task-02-ownership-tests.log` passed all four packages including new coverage for persisted stop-plan absence, active persisted runtime deletion refusal, launch-ref confirmation refusal, stop-owner rollback (exact claim, newer claim preservation, force-upgrade restoration), queued dispatch reservation cleanup on admission refusal, busy session lock refusal under request cancellation, and transition-failure rollback; three existing deletion fixtures were updated to model runtime teardown clearing the persisted row, matching the reviewed absence requirement and passing the full orchestrator/executor/handlers packages locally. Refreshed web evidence in `task-03-web-tests.log` passed required 2 files/51 tests and typecheck, additional 11 files/140 tests (191 total across 13 files), plus `lint`, `lint:i18n`, and `i18n:check`. Rebuilt and reran both Playwright specs: desktop chromium 8 passed (2.2m) and mobile-chrome 8 passed (1.7m) with fresh captures for every listed path. Focused review tests cover single in-flight reconciliation owner, 15s membership budget, HTTP 401/403 vs 503/timeout classification, status execution/freshness binding, operation generation guard against newer actions, forwarded captured identity with empty incarnation, retained Delete removal callback across Refresh, coordinated membership merge/invalidation, retaining the visible delete target when publication invalidates the membership read generation (synchronous or microtask), restart feedback clearing without clearing newer failures, visible checking-toast dismissal on menu Refresh, malformed/inconsistent membership rejection, inconclusive-check blocking with preserved read-only Refresh after toast dismissal, read-generation revalidation before deletion proof, a server-side stop preparation budget with side effects applied only after successful preparation, and 44px phone/coarse-pointer session dropdown action hit areas.
- **Task 03** — Required `(cd apps/web && pnpm test hooks/domains/session/use-session-actions.test.ts components/task/mobile/mobile-sessions-section.test.tsx && pnpm run typecheck)` passed (2 files, 51 tests, typecheck clean). Additional shutdown/restart/recovery suites passed (11 files, 140 tests; 191 total across 13 files), including focused coverage for delete-target retention on synchronous and microtask membership invalidation during publication, inline refusal then fresh Stop with current identity, dismissed and auto-expired failed toasts clearing feedback and allowing fresh Stop without stale retry, pending/checking interlock preservation, fresh restart after finished failure, Refresh staying reachable for checking-pending/offline/changed toast and inline changed feedback, sequential checking-toast dismissal then confirmed Refresh with one stop, tab menu Refresh enabled while lifecycle actions stay disabled, mobile row menu Refresh while checking, and real ToastProvider `onDismiss` on close and timer expiry. `pnpm run lint`, `pnpm run lint:i18n`, and `pnpm run i18n:check` passed with pseudo locale in sync and all locales complete. Managed E2E runs passed: chromium `tests/task/session-shutdown.spec.ts` 8 passed (2.2m); mobile-chrome `tests/task/mobile-session-shutdown.spec.ts` 8 passed (1.7m), both with strict gateway assertions. Refreshed captures were inspected: desktop uses bottom-left toast placement with keyboard-focusable Retry/Refresh and disabled lifecycle actions alongside enabled checking menu Refresh; phone keeps inline progress and full-width touch actions; finished failures no longer lock fresh eligible actions; success adds no new notification.
- **Documentation gates** — `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, `python3 scripts/plan.py validate docs/plans/session-shutdown-recovery`, and `git diff --check -- docs/plans/session-shutdown-recovery` passed. Final review-check handoff validation is recorded after the delivery doc refresh.

## Risks

A delayed cleanup callback could remove a replacement or leave work running. Block release on the launch-race scenario. A terminal session row can precede physical shutdown. Require actual runtime evidence. Keep the shutdown budget independent of UI timeouts and verify restart ordering.
