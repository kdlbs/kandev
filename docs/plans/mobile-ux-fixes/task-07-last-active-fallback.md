---
id: "07-last-active-fallback"
specification_version: 1
title: "Open the most recently active session"
status: completed
wave: 2
depends_on:
  - 01-session-memory
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-TASK-AGENT-TAB-RECONCILIATION-003
acceptance_criteria:
  - AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.6
system_design:
  - ../../specs/ui/system-design/task-agent-tab-reconciliation.md
---

# Task 07: Open the most recently active session

## Summary

Without a remembered session, a task opens its most recently active session
instead of the primary. The summary exposes that activity time, and the server
boot selection and every web entry path use the same order.

## In scope

- `last_activity_at` on session summaries, one web resolver and the boot selection.

## Out of scope

- Session list ordering, primary ownership and the remembered-session storage.

## Acceptance

- With no saved choice, board, switcher, preview and direct URL open the same
  most recently active session.
- A saved choice, explicit link, pending action or workflow focus still wins.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/task/repository/sqlite/session_summary.go", "apps/backend/internal/task/repository/sqlite/session_summary_model_cases_test.go", "apps/backend/internal/task/dto/dto.go", "apps/backend/internal/backendapp/boot_state_task_detail.go", "apps/web/lib/types/http.ts", "apps/web/lib/session/entry-session.ts", "apps/web/lib/session/entry-session.test.ts", "apps/web/lib/ssr/session-page-state.ts", "apps/web/components/task/task-select-helpers.ts", "apps/web/components/task/mobile/session-task-switcher-sheet-selection.ts", "apps/web/components/kanban-with-preview.tsx", "apps/web/src/task-route-projection.ts", "apps/web/e2e/tests/task/mobile-task-last-focused-session.spec.ts"], "scenarios": [{"id": "no-saved-choice", "ac": ["AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.6"], "owner": "07-last-active-fallback", "setup": "a task whose non-primary session had the latest turn, then renamed primary; empty browser storage", "action": "open it from the board, then by direct URL in another new context", "expected": "the non-primary session is shown both times", "check": "extend mobile-task-last-focused-session.spec.ts", "surfaces": ["phone/session"]}, {"id": "activity-field", "ac": ["AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.6"], "owner": "07-last-active-fallback", "setup": "sessions with turns, user messages, lifecycle-only turns and a metadata write", "action": "list session summaries", "expected": "last_activity_at moves only for turns and user messages", "check": "Go repository test", "surfaces": []}]}
```

## Verification

- no-saved-choice (AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.6): the primary is older and renamed afterwards; open with empty storage; expect the active non-primary session. Likely failure: an entry path still returns the primary from cached state.
- activity-field (AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.6): list summaries after bookkeeping writes; expect the time unchanged.

```bash
(cd apps/backend && go test ./internal/task/repository/sqlite -run SessionSummary -count=1)
(cd apps/backend && go test ./internal/backendapp -run TaskDetail -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test -- lib/session/entry-session.test.ts components/task/task-select-helpers)
(cd apps/web && pnpm run typecheck)
make build-backend build-web
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-last-focused-session.spec.ts)
```

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/session_summary.go`
- `apps/backend/internal/task/repository/sqlite/session_summary_model_cases_test.go`
- `apps/backend/internal/task/dto/dto.go`
- `apps/backend/internal/backendapp/boot_state_task_detail.go`
- `apps/web/lib/types/http.ts`
- `apps/web/lib/session/entry-session.ts`
- `apps/web/lib/session/entry-session.test.ts`
- `apps/web/lib/ssr/session-page-state.ts`
- `apps/web/components/task/task-select-helpers.ts`
- `apps/web/components/task/mobile/session-task-switcher-sheet-selection.ts`
- `apps/web/components/kanban-with-preview.tsx`
- `apps/web/src/task-route-projection.ts`
- `apps/web/e2e/tests/task/mobile-task-last-focused-session.spec.ts`

## Dependencies

01-session-memory.

## Risks

- First open of a task with no saved choice waits for the session list.
- The summary query runs for SQLite and Postgres. Postgres needs CI.
- Primary-session AC 001.5 still replaces a dead selected session; keep it covered.

## Parallelism

`sequential`

## Inputs

- `LoadTaskLastActivity` in `task_status_summary.go`: activity sources to reuse.
- `resolveTaskDetailSessionID` and `lastSessionByTaskState` in the boot state.
- `resolveTaskSessionId`, `resolvePreferredSessionId`, `resolveDefaultSessionId`.
- The boot selection fills `lastSessionByTaskId`. It must not outrank a saved choice.

## Results

Completed. Targeted SQLite/backend tests passed for last activity and boot selection; the PostgreSQL variant was skipped because `KANDEV_TEST_POSTGRES_DSN` was unset. The entry-session resolver passed all four unit tests and web typecheck passed. Mobile E2E confirmed the latest session opens from the board and from a direct URL in a clean browser context.
