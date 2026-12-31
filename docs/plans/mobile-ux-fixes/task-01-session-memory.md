---
id: "01-session-memory"
specification_version: 1
title: "Remember the last focused session per device"
status: completed
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-TASK-AGENT-TAB-RECONCILIATION-003
acceptance_criteria:
  - AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.5
system_design:
  - ../../specs/ui/system-design/task-agent-tab-reconciliation.md
---

# Task 01: Remember the last focused session per device

## Summary

The last focused session moves from `sessionStorage` to `localStorage`, so a new tab or relaunch opens it.

## In scope

- `getStoredLastSession`, `setStoredLastSession` and cleanup in `local-storage.ts`.

## Out of scope

- Cross-device sync and tab layout storage.

## Acceptance

- A new tab opens the session last picked on that device.
- Deleting the task removes the key.

## Scenarios

```json
{"version": 1, "inputs": ["apps/web/lib/local-storage.ts", "apps/web/lib/local-storage.test.ts", "apps/web/e2e/tests/task/mobile-task-last-focused-session.spec.ts"], "scenarios": [{"id": "new-tab", "ac": ["AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.5"], "setup": "a task with two sessions, the second picked", "action": "open a new page in the same context and open the task", "expected": "the second session is shown", "check": "extend mobile-task-last-focused-session.spec.ts", "surfaces": ["phone/session"], "owner": "01-session-memory"}]}
```

## Verification

- new-tab (AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.5): a task with two sessions, the second picked; open a new page in the same context and open the task; expect the second session is shown. Check: extend mobile-task-last-focused-session.spec.ts.

```bash
(cd apps/web && pnpm test -- lib/local-storage.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps && pnpm install --frozen-lockfile)
make build-backend build-web
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-last-focused-session.spec.ts)
```

## Files likely touched

- `apps/web/lib/local-storage.ts`
- `apps/web/lib/local-storage.test.ts`
- `apps/web/e2e/tests/task/mobile-task-last-focused-session.spec.ts`

## Dependencies

None.

## Risks

- Tabs on one device now share the stored value. A live page keeps its in-memory value.

## Parallelism

`sequential`

## Inputs

- `apps/web/lib/local-storage.ts`: `LAST_SESSION_PREFIX`, `cleanupTaskStorage`.
- `apps/web/lib/session/last-focused-session.ts`: the only reader.

## Results

Completed. The local-storage test and the seven-file Vitest run passed. `pnpm run typecheck` passed. The mobile E2E case `returning to a task after a reload opens its last chosen session` passed with a separate page in the same browser context; it verifies the remembered choice wins over newer activity in the primary session.
